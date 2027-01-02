#include <vector>

namespace shop {

template <typename T>
class Cart {
public:
    Cart() : n_(0) {}

    int total(const std::vector<T> &xs) const {
        int n = 0;
        for (auto &x : xs) {
            if (x && n > 0) { n += 1; }
        }
        auto f = [&](int k) { return k > 0 ? k : -k; };
        return f(n);
    }

private:
    int n_;
};

int Helper::run(int a) {
    // } comment
    return a ? 1 : 0;
}

}  // namespace shop
