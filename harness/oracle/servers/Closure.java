// Gson is shaded inside the pinned Closure Compiler jar.
import com.google.javascript.jscomp.jarjar.com.google.gson.Gson;
import com.google.javascript.jscomp.*;
import com.google.javascript.rhino.JSDocInfo;
import com.google.javascript.rhino.Node;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;

// Oracle server for Closure Compiler (formal-plan.md 1.3). Protocol: see ../PROTOCOL.md.
// Usage: java -cp closure-compiler.jar Closure.java
public class Closure {
  static boolean accepts(String input) {
    // A type inside a JSDoc comment cannot contain "*/"; such an input would
    // close the comment and let Closure judge a different annotation (DR-087).
    if (input.contains("*/")) {
      return false;
    }
    Compiler c = new Compiler(new PrintStream(OutputStream.nullOutputStream()));
    CompilerOptions o = new CompilerOptions();
    o.setLanguageIn(CompilerOptions.LanguageMode.UNSUPPORTED);
    o.setWarningLevel(DiagnosticGroups.LINT_CHECKS, CheckLevel.OFF);
    CompilationLevel.WHITESPACE_ONLY.setOptionsForCompilationLevel(o);
    for (String g : new String[] {"checkTypes", "nonStandardJsDocs", "jsdocMissingType"}) {
      o.setWarningLevel(DiagnosticGroups.forName(g), CheckLevel.WARNING);
    }
    o.setPreserveTypeAnnotations(true);
    c.compile(
        List.of(SourceFile.fromCode("externs.js", "")),
        List.of(SourceFile.fromCode("a.js", "/** @param {" + input + "} x */\nfunction f(x) {}")),
        o);
    if (!c.getErrors().isEmpty() || !c.getWarnings().isEmpty()) {
      return false;
    }
    Node script = c.getRoot().getLastChild().getFirstChild();
    Node f = script == null ? null : script.getFirstChild();
    JSDocInfo info = f == null ? null : f.getJSDocInfo();
    return info != null && info.getParameterType("x") != null;
  }

  public static void main(String[] args) throws IOException {
    Gson gson = new Gson();
    BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
    PrintStream out = new PrintStream(new FileOutputStream(FileDescriptor.out), true, StandardCharsets.UTF_8);
    for (String line; (line = in.readLine()) != null; ) {
      String input = gson.fromJson(line, String.class);
      Map<String, Object> res;
      try {
        res = Map.of("input", input, "accepted", accepts(input));
      } catch (Throwable t) {
        res = Map.of("input", input, "error", t.toString());
      }
      out.println(gson.toJson(res));
    }
  }
}
