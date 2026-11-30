package rustdeps

import (
	"reflect"
	"strings"
	"testing"
)

func parsePaths(t *testing.T, source string) []string {
	t.Helper()
	file, err := ParseFile([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, path := range file.Paths {
		written := strings.Join(path.Segments, "::")
		if len(path.Scope) > 0 {
			written += " in " + strings.Join(path.Scope, "::")
		}
		paths = append(paths, written)
	}
	return paths
}

func TestParseFilePaths(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"use", `use crate::a::B;`, []string{"crate::a::B"}},
		{"use list", `use crate::{a::B, c::{self, D as E}};`, []string{"crate::a::B", "crate::c", "crate::c::D"}},
		{"glob", `use super::a::*;`, []string{"super::a"}},
		{"bare glob", `use super::*;`, []string{"super"}},
		{"renamed to _", `use crate::a::Tr as _;`, []string{"crate::a::Tr"}},
		{"leading ::", `use ::dep::a::B;`, []string{"::dep::a::B"}},
		{"type", `fn f(x: crate::a::B) {}`, []string{"crate::a::B"}},
		{"call", `fn f() { crate::a::run(); }`, []string{"crate::a::run"}},
		{"generic arguments", `fn f() { crate::a::B::<crate::c::D>::new(); }`, []string{"crate::a::B", "crate::c::D"}},
		{"qualified type", `fn f() { <crate::a::B as crate::c::Tr>::run(); }`, []string{"crate::a::B", "crate::c::Tr"}},
		{"macro name", `fn f() { crate::a::log!(1); }`, []string{"crate::a::log"}},
		{"macro argument", `fn f() { vec![crate::a::B::new(), x.y, self::c::D { e: super::g::H }]; }`,
			[]string{"crate::a::B::new", "self::c::D", "super::g::H"}},
		{"$crate", `macro_rules! m { () => { $crate::a::run() }; }`, []string{"crate::a::run"}},
		{"inline module", `mod inner { use super::a::B; mod deep { use super::super::c::D; } }`,
			[]string{"super::a::B in inner", "super::super::c::D in inner::deep"}},
		{"raw identifier", `use crate::r#type::T; mod r#mod { use super::a::B; }`, []string{"crate::type::T", "super::a::B in mod"}},
		{"visibility", `pub(in crate::a) struct S; pub(crate) fn f() {}`, nil},
		{"test function", "#[test]\nfn t() { crate::a::run(); }", nil},
		{"test module", "#[cfg(test)]\nmod tests { use crate::a::B; }", nil},
		{"test use", "#[cfg(test)]\nuse crate::a::B;\nuse crate::c::D;", []string{"crate::c::D"}},
		{"not test", "#[cfg(not(test))]\nuse crate::a::B;", []string{"crate::a::B"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parsePaths(t, tc.source); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("paths = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseFileCountsPublicTypes(t *testing.T) {
	file, err := ParseFile([]byte(`
pub trait A {}
pub(crate) trait B {}
trait Private {}
pub struct C;
pub enum D {}
pub union E { x: u8 }
struct Hidden;
pub type Alias = C;
#[cfg(test)]
pub trait OnlyInTests {}
`))
	if err != nil {
		t.Fatal(err)
	}
	if file.PublicTypes != 5 || file.PublicTraits != 2 {
		t.Errorf("public types = %d, traits = %d, want 5 and 2", file.PublicTypes, file.PublicTraits)
	}
}
