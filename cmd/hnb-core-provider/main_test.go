package main

import "testing"

func TestRoleSet(t *testing.T) {
	roles := roleSet(" gateway,storage,unknown ")
	if !roles["gateway"] || !roles["storage"] || len(roles) != 2 {
		t.Fatalf("roles = %+v", roles)
	}
	if names := roleNames(roles); len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
	if len(roleSet("")) != 0 {
		t.Fatal("empty role set accepted")
	}
}
