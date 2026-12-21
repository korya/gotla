"""Check both translators' complete modules with the original dependencies."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile


from author import BLOCK


def validate(java, jar, module, text, dependencies):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for folder in dependencies:
            for src in folder.glob("*.tla"):
                if not (root / src.name).exists():
                    shutil.copyfile(src, root / src.name)
        (root / module.name).write_bytes(text)
        check = subprocess.run(
            [java, "-Djava.io.tmpdir=" + tmp, "-cp", jar, "tla2sany.SANY", module.name],
            cwd=tmp, timeout=30, stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        if (check.returncode or "Semantic processing of module " + module.stem not in check.stdout
                or "!! WARNING: The PlusCal" in check.stdout
                or "!! WARNING: The TLA+ translation" in check.stdout
                or re.search(r"(?i)errors?:|abort|exception|parse error|fatal error|semantic errors",
                             check.stdout)):
            raise ValueError(check.stdout)


def compare(run, examples, libraries, binary):
    report = json.loads((run / "results.json").read_text())
    pins = json.loads(Path("testdata/tools.json").read_text())
    digests = {tool["Name"]: tool["SHA256"] for tool in pins}
    java, jar = (Path(report[key]["Path"]) for key in ("Java", "Jar"))
    for name, path in (("java", java), ("tlc", jar)):
        if hashlib.sha256(path.read_bytes()).hexdigest() != digests[name]:
            raise ValueError(f"unexpected {name} digest")
    count = 0
    for i, case in enumerate(report["Cases"]):
        if case["Failure"] or case["Directory"] != f"{i:03d}":
            raise ValueError(f"incomplete run at {i}")
        if case["Rejection"]:
            continue
        work = run / case["Directory"]
        module, = (work / "fresh").glob("*.tla")
        reference = module.read_bytes()
        body = (work / "native-body.tla").read_bytes()
        if hashlib.sha256(body).hexdigest() != case["Native"]["BodySHA256"]:
            raise ValueError(f"changed native body at {i}")
        begin, end = re.split(rb"(?ms)^[ \t]*\\\*+ *BEGIN TRANSLATION.*?^[ \t]*\\\*+ *END TRANSLATION[^\n]*\n", reference)
        src = Path(case["Path"])
        dependencies = []
        if case["Path"].startswith("specifications/"):
            src = examples / case["Path"]
            if hashlib.sha256(src.read_bytes()).hexdigest() != case["SourceSHA256"]:
                raise ValueError(f"changed input at {i}")
            dependencies = [src.parent, *libraries]
        native = begin + body + end
        if binary:
            with tempfile.TemporaryDirectory() as tmp:
                staged = Path(tmp) / module.name
                staged.write_bytes(BLOCK.sub(b"", src.read_bytes()))
                native = subprocess.check_output([binary, "translate", staged], timeout=20)
                if BLOCK.search(native)[2].replace(b"\r\n", b"\n") != body:
                    raise ValueError(f"preview mismatch at {i}")
        for text in (reference, native):
            validate(java, jar, module, text, dependencies)
        count += 1
    if count != 43:
        raise ValueError(f"Expected 43 positive cases, saw {count}")
    print(count, "module pairs accepted by SANY")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run", type=Path)
    parser.add_argument("examples", type=Path)
    parser.add_argument("libraries", type=Path, nargs="+")
    parser.add_argument("--binary", type=Path, help="validate complete native previews with markers")
    args = parser.parse_args()
    compare(args.run, args.examples, args.libraries, args.binary)
