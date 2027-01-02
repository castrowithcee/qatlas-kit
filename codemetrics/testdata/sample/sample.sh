#!/bin/sh
# Invented script.
echo "# not a comment"   # trailing
echo 'it''s # still text'
echo $# ${#x} a\#b
cat <<EOF
EOF

# two
# lines
x="multi
# inside string
line"
