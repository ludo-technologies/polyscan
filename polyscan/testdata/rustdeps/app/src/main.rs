use engine::store::Store;
use engine::Item;

fn main() {
    let mut store = Store::default();
    Item { id: 1 }.save(&mut store);
}
