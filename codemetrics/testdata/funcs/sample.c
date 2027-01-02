#include <stdio.h>
#define SWAP(a, b) { int t = a; a = b; b = t; }

struct point { int x, y; };

/* } in a comment */
static int clamp(int v, int lo, int hi)
{
    if (v < lo || v > hi) {
        return v < lo ? lo : hi;
    }
    return v;
}

int main(int argc, char **argv) {
    const char *s = "}{";
    char c = '{';
    for (int i = 0; i < argc; i++) {
        switch (i) {
        case 0:
            break;
        case 1:
            break;
        default:
            while (c && s) { c = 0; }
        }
    }
    return 0;
}
