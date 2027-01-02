// Invented.
/* outer /* nested */ end */
let a = r#"// "quoted" /* not */"#;
let b = r"/* nope */";
let c = '"'; // trailing
let l: &'a str = "x"; /* inline */
