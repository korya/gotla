package pcal;
import java.nio.file.Files;
import java.nio.file.Path;

// Diagnostic only. One pinned input per JVM, with its existing translation removed.
public final class TreeStages {
    public static void main(String[] args) throws Throwable {
        PcalParams.resetParams();
        var lines = trans.removeTabs(Files.readAllLines(Path.of(args[0])));
        for (int i = 0; i < lines.size(); i++) {
            int col = lines.get(i).indexOf("PlusCal options");
            if (col < 0) continue;
            PcalParams.optionsInFile = true;
            ParseAlgorithm.ProcessOptions(lines, new IntPair(i, col + "PlusCal ".length()));
            break;
        }
        var mapping = new TLAtoPCalMapping();
        PcalParams.tlaPcalMapping = mapping;
        for (int i = 0; i < lines.size(); i++) {
            String line = lines.get(i);
            boolean fair = line.contains("--fair algorithm");
            String marker = fair ? "--fair" : "--algorithm";
            int offset = line.indexOf(marker);
            if (offset < 0) continue;
            int col = offset + marker.length();
            mapping.algColumn = col;
            mapping.algLine = i;
            ParseAlgorithm.uncomment(lines, i, col);
            var reader = new PcalCharReader(lines, i, col, lines.size(), 0);
            var tree = ParseAlgorithm.getAlgorithm(reader, fair);
            var dir = Path.of(args[1]);
            Files.writeString(dir.resolve("parsed"), tree.toString());
            var generator = new PCalTLAGenerator(tree);
            generator.removeNameConflicts();
            Files.writeString(dir.resolve("resolved"), tree.toString());
            generator.translate();
            Files.writeString(dir.resolve("translated"), tree.toString());
            return;
        }
        throw new IllegalArgumentException("missing algorithm");
    }
}
