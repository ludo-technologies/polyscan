use crate::store::Store;

pub trait Named {
    fn name(&self) -> String;
}

pub struct Item {
    pub id: u32,
}

impl Item {
    pub fn save(&self, store: &mut Store) {
        store.put(self.id);
    }
}

#[cfg(test)]
mod tests {
    use crate::store::disk::Disk;

    #[test]
    fn saves() {
        let _ = Disk::default();
    }
}
