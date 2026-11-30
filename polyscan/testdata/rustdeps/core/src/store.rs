pub mod disk;

pub struct Store {
    ids: Vec<u32>,
}

impl Store {
    pub fn put(&mut self, id: u32) {
        self.ids.push(id);
    }

    pub fn first(&self) -> Option<crate::model::Item> {
        self.ids.first().map(|id| crate::model::Item { id: *id })
    }
}
