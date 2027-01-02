namespace Shop
{
    [Serializable]
    public class Cart
    {
        public int Size { get; set; }

        [Fact(Skip = "{")]
        public int Total(int[] xs)
        {
            var n = 0;
            foreach (var x in xs)
            {
                if (x > 1 && x < 9 || x == 0)
                {
                    n += x;
                }
            }
            int? maybe = null;
            Func<int, int> f = (k) => { return k > 0 ? k : 0; };
            return n switch { 0 => 1, 1 => 2, _ => 3 };
        }

        public void Run<T>(T x) where T : class
        {
            try { } catch (Exception) { }
        }
    }
}
