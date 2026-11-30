use super::Store;
use crate::Item;

#[derive(Default)]
pub struct Disk {
    pub path: String,
}

impl Disk {
    pub fn load(&self, store: &mut Store, item: &Item) {
        store.put(item.id);
    }
}
