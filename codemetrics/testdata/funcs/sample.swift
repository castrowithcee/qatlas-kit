import Foundation

struct Cart {
    var items: [Int]

    init?(items: [Int]) {
        guard !items.isEmpty else { return nil }
        self.items = items
    }

    // } comment
    func total() -> Int {
        var n = 0
        for i in items {
            if i > 1 && i < 9 || i == 0 {
                n += i
            }
        }
        let label = "{\(n)}"
        switch n {
        case 1:
            break
        default:
            break
        }
        let f = { (k: Int) in k > 0 ? k : 0 }
        return f(n) + label.count
    }
}

@discardableResult
func helper(a: Int) -> Int {
    return a
}
