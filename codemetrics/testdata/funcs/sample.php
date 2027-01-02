<?php
// } in a comment
namespace Shop;

class Cart
{
    public function total(array $items): int
    {
        $n = 0;
        foreach ($items as $i) {
            if ($i > 1 && $i < 9 || $i == 0) {
                $n += $i;
            } elseif ($i) {
                $n--;
            }
        }
        $f = function ($x) use ($n) { return $x + $n; };
        return $n ? 1 : match (true) { $n > 3 => 1, default => 2 };
    }

    private static function name(): string { return "}"; }
}

function helper($a) {
    return $a;
}
