package inspect

import "testing"

func TestInspect(t *testing.T) {
	for _, name := range []string{"system", "cpu", "memory", "disk", "network", "service"} {
		if _, err := Query(name, "nginx.service"); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", "--help", "a;id", "a\nb", "../svc"} {
		if _, err := Query("service", bad); err == nil {
			t.Fatal(bad)
		}
	}
	v, err := Parse("disk", "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/root 100 62 38 62% /\n")
	if err != nil || v["usage_percent"] != 62 {
		t.Fatal(v, err)
	}
	if _, err = Parse("disk", ""); err == nil {
		t.Fatal("empty")
	}
}
