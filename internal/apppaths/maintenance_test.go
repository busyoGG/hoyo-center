package apppaths

import "testing"

func TestMaintenanceLeaseExcludesOtherProcesses(t *testing.T) {
	root := t.TempDir()
	a, e := AcquireLease(root)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := AcquireLease(root)
	if e != nil {
		t.Fatal(e)
	}
	if a.Exclusive() == nil {
		t.Fatal("exclusive lock allowed another shared owner")
	}
	b.Close()
	if e = a.Exclusive(); e != nil {
		t.Fatal(e)
	}
	if c, e := AcquireLease(root); e == nil {
		c.Close()
		t.Fatal("maintenance allowed operational entry")
	}
	a.Shared()
	c, e := AcquireLease(root)
	if e != nil {
		t.Fatal(e)
	}
	c.Close()
}
