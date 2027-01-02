-- Invented.
/* block
   comment */
SELECT '-- not a comment', 'it''s /* text */' FROM t; -- trailing
SELECT "a--b" FROM t;
