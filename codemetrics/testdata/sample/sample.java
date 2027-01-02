// Invented.
package demo;

/* block
   two lines */
class A {
    String s = "// not a comment";
    String t = """
        /* text block */
        // still text
        """;
    char c = '"'; // trailing
}
