// } in a comment
use std::fmt;

pub struct Cart { items: Vec<i32> }

impl Cart {
    pub fn total(&self) -> i32 {
        let mut n = 0;
        for i in &self.items {
            if *i > 1 && *i < 9 || *i == 0 {
                n += i;
            }
        }
        let c = '{';
        match n {
            0 => 1,
            1 | 2 => 2,
            _ => 3,
        };
        let f = |x: i32| { if x > 0 { x } else { 0 } };
        f(n) + c as i32
    }
}

impl fmt::Display for Cart {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{{}}")
    }
}

#[cfg(test)]
mod tests {
    #[test]
    fn it_works() {
        loop { break; }
    }
}
