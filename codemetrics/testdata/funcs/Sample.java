package shop;

public class Sample {
    /* } */
    @Override
    public String toString() {
        return "{" + 1;
    }

    public static <T> int count(java.util.List<T> xs, int n) throws Exception {
        int c = 0;
        for (T x : xs) {
            if (x != null && n > 0 || c < 2) {
                c += n > 1 ? 1 : 2;
            }
        }
        Runnable r = () -> {
            if (c > 0) { return; }
        };
        switch (n) {
            case 1:
                break;
            case 2:
                break;
            default:
        }
        try {
            r.run();
        } catch (RuntimeException e) {
            return 0;
        }
        return c;
    }

    interface Visitor {
        default void visit() { }
    }

    Sample() {
    }
}
