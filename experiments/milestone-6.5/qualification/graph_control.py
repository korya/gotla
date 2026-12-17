"""Independent four-node check and deterministic input for the sampling control."""

import argparse
from pathlib import Path


def check(mask):
    # Row i is the set of outgoing neighbors of node i. A path may
    # contain one to four nodes, including the starting node.
    edges = [(mask >> (4 * i)) & 15 for i in range(4)]
    sets = range(16)
    outgoing = [0] * 16
    for s in sets:
        for i in range(4):
            if s & (1 << i):
                outgoing[s] |= edges[i]
    reach = list(sets)
    for _ in range(3):
        reach = [s | outgoing[s] for s in reach]

    if reach[0]:
        return "Reachable3"
    for s in sets:
        if s & ~reach[s]:
            return "Reachable0"
        for t in sets:
            if not (outgoing[s] & ~(s | t)) and (s | reach[t]) != reach[s | t]:
                return "Reachable1"
        for i in range(4):
            if s & (1 << i) and reach[s] != reach[s | edges[i]]:
                return "Reachable2"
    return None


def graph(mask):
    rows = []
    for i in range(4):
        targets = [f"n{j+1}" for j in range(4) if mask & (1 << (4 * i + j))]
        rows.append(f"n{i+1} :> {{" + ", ".join(targets) + "}")
    return "(" + " @@ ".join(rows) + ")"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--emit", action="store_true", help="print the replacement definition")
    args = parser.parse_args()
    if args.emit:
        masks = list(map(int, Path(__file__).with_name("graph-masks.txt").read_text().split(",")))
        if len(masks) != 130 or masks != sorted(set(masks)) or not all(0 <= n < 65536 for n in masks):
            raise SystemExit("Invalid graph sample")
        print("CONSTANTS n1,n2,n3,n4\nRandomSuccSet == {")
        print(",\n".join(map(graph, masks)))
        print("}")
        return

    for mask in range(65536):
        failed = check(mask)
        if failed:
            raise SystemExit(f"{failed} failed on {graph(mask)}")
    print("Reachable0 through Reachable3 hold for all 65,536 four-node graphs.")


if __name__ == "__main__":
    main()
