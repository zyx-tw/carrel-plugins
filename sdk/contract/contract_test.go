package contract

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// good is a plugin with one member tool on an object, as the tag example has.
func good() *pluginpb.DescribeResponse {
	return &pluginpb.DescribeResponse{
		Name: "tag", Version: "0.1.0", Contract: Revision,
		Quota:   []*pluginpb.QuotaDimension{{Name: "tags", DefaultLimit: 8, Title: "Tags"}},
		Objects: []*pluginpb.ObjectKind{{Name: "tag", Charges: []*pluginpb.Charge{{Dimension: "tags", Amount: 1}}}},
		Operations: []*pluginpb.OperationType{{
			Name: "add", Member: true, ObjectKind: "tag", ObjectEffect: "create", ObjectParam: "tag",
			ParamsSchema: `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"type":"string"}},"required":["machine","tag"]}`,
		}},
	}
}

func TestAGoodDescribeBreaksNoRule(t *testing.T) {
	if errs := Check(good()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
}

func TestCheckNamesEachBrokenRule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"bad name", func(d *pluginpb.DescribeResponse) { d.Name = "Tag" }, "name"},
		{"no SemVer", func(d *pluginpb.DescribeResponse) { d.Version = "1.0" }, "SemVer"},
		{"old contract", func(d *pluginpb.DescribeResponse) { d.Contract = 9 }, "contract 9"},
		{"carrel's dimension", func(d *pluginpb.DescribeResponse) { d.Quota[0].Name = "vcpu" }, "counts this dimension itself"},
		{"envelope parameter", func(d *pluginpb.DescribeResponse) {
			d.Operations[0].ParamsSchema = `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"type":"string"},"tenant":{"type":"string"}},"required":["machine","tag"]}`
		}, `"tenant"`},
		{"member without machine", func(d *pluginpb.DescribeResponse) {
			d.Operations[0].ParamsSchema = `{"type":"object","properties":{"tag":{"type":"string"}},"required":["tag"]}`
		}, `require a top-level "machine"`},
		{"outside ref", func(d *pluginpb.DescribeResponse) {
			d.Operations[0].ParamsSchema = `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"$ref":"https://example.org/s.json"}},"required":["machine","tag"]}`
		}, "does not compile"},
		{"rewinds without stopped", func(d *pluginpb.DescribeResponse) { d.Operations[0].Rewinds = true }, "must also declare stopped"},
		{"unknown kind", func(d *pluginpb.DescribeResponse) { d.Operations[0].ObjectKind = "label" }, "not one the plugin declares"},
		{"undeclared charge", func(d *pluginpb.DescribeResponse) { d.Objects[0].Charges[0].Dimension = "labels" }, "does not declare"},
		{"carrel's result key", func(d *pluginpb.DescribeResponse) {
			d.Objects[0].Name = "task"
			d.Operations[0].ObjectKind = "task"
		}, "Carrel's"},
		{"twice", func(d *pluginpb.DescribeResponse) {
			d.Operations = append(d.Operations, proto.Clone(d.Operations[0]).(*pluginpb.OperationType))
		}, "declared twice"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := good()
			c.change(d)
			errs := Check(d)
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", errs, c.want)
		})
	}
}

// scheduled is good with a use operation Carrel runs every day on each tag,
// and a dimension that counts per site.
func scheduled() *pluginpb.DescribeResponse {
	d := good()
	d.Quota[0].PerSite = true
	d.Operations = append(d.Operations, &pluginpb.OperationType{
		Name: "touch", Member: true, ObjectKind: "tag", ObjectEffect: "use", ObjectParam: "tag",
		ParamsSchema: `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"type":"string"},"note":{"type":"string"}},"required":["machine","tag"]}`,
	})
	d.Objects[0].Schedule = &pluginpb.Schedule{Operation: "touch", IntervalHours: 24}
	return d
}

func TestAScheduleBreaksNoRule(t *testing.T) {
	if errs := Check(scheduled()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	// The fields need no contract of their own: an agent that does not know
	// them drops them, so an older revision may carry them.
	d := scheduled()
	d.Contract = 1
	if errs := Check(d); len(errs) > 0 {
		t.Fatalf("Check of contract 1: %v", errs)
	}
}

func TestCheckNamesEachBrokenScheduleRule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"no interval", func(d *pluginpb.DescribeResponse) { d.Objects[0].Schedule.IntervalHours = 0 }, "interval_hours"},
		{"too long", func(d *pluginpb.DescribeResponse) { d.Objects[0].Schedule.IntervalHours = 721 }, "interval_hours"},
		{"unknown operation", func(d *pluginpb.DescribeResponse) { d.Objects[0].Schedule.Operation = "poke" }, "not one the plugin declares"},
		{"a create", func(d *pluginpb.DescribeResponse) { d.Objects[0].Schedule.Operation = "add" }, "uses an object"},
		{"admin only", func(d *pluginpb.DescribeResponse) { d.Operations[1].Member = false }, "member operation"},
		{"more required", func(d *pluginpb.DescribeResponse) {
			d.Operations[1].ParamsSchema = `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"type":"string"},"note":{"type":"string"}},"required":["machine","tag","note"]}`
		}, "requires note"},
		{"two kinds", func(d *pluginpb.DescribeResponse) {
			d.Objects = append(d.Objects, &pluginpb.ObjectKind{Name: "label", Schedule: &pluginpb.Schedule{Operation: "touch", IntervalHours: 1}})
		}, "more than one object kind has a schedule"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := scheduled()
			c.change(d)
			errs := Check(d)
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", errs, c.want)
		})
	}
}

// siteWide is good as a site_wide plugin whose tags belong to the tenant:
// the create names no machine.
func siteWide() *pluginpb.DescribeResponse {
	d := good()
	d.SiteWide = true
	d.Objects[0].Tenant = true
	d.Operations[0].ParamsSchema = `{"type":"object","properties":{"machine":{"type":"string"},"tag":{"type":"string"}},"required":["tag"]}`
	d.Operations = append(d.Operations, &pluginpb.OperationType{
		Name: "status", Member: true, ReadOnly: true,
		ParamsSchema: `{"type":"object","properties":{}}`,
	})
	return d
}

func TestASiteWidePluginBreaksNoRule(t *testing.T) {
	if errs := Check(siteWide()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	d := siteWide()
	d.Contract = 1
	if errs := Check(d); len(errs) > 0 {
		t.Fatalf("Check of contract 1: %v", errs)
	}
}

func TestCheckNamesEachBrokenTenantRule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"not site_wide", func(d *pluginpb.DescribeResponse) { d.SiteWide = false }, "needs a site_wide plugin"},
		{"member without machine, not site_wide", func(d *pluginpb.DescribeResponse) {
			d.SiteWide, d.Objects[0].Tenant = false, false
		}, "unless the plugin is site_wide"},
		{"holds", func(d *pluginpb.DescribeResponse) { d.Objects[0].Holds = []string{"migrate"} }, "declares no holds"},
		{"disk", func(d *pluginpb.DescribeResponse) { d.Objects[0].Disk = true }, "neither takes disk nor parks"},
		{"per machine", func(d *pluginpb.DescribeResponse) { d.Objects[0].Charges[0].Per = "cpu" }, "per no machine fact"},
		{"stopped", func(d *pluginpb.DescribeResponse) { d.Operations[0].Stopped = true }, "cannot stop the machine or rewind"},
		{"machine kind without machine", func(d *pluginpb.DescribeResponse) { d.Objects[0].Tenant = false }, `an operation on an object must require a top-level "machine"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := siteWide()
			c.change(d)
			errs := Check(d)
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", errs, c.want)
		})
	}
}

// owner is a site-wide plugin whose tenant kind owns a machine and runs a
// step in it (revision 5).
func owner() *pluginpb.DescribeResponse {
	d := siteWide()
	d.Objects[0].Machines = 1
	d.Objects[0].Guest = &pluginpb.GuestChannel{
		Steps: []*pluginpb.GuestStep{{Name: "setup", Command: []string{"/usr/bin/apt-get", "install", "-y", "nginx"}}},
		Paths: []string{"/etc/nginx/conf.d"},
	}
	return d
}

func TestAKindThatOwnsMachinesBreaksNoRule(t *testing.T) {
	if errs := Check(owner()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	// A plugin may set the fields and still declare an older revision.
	d := owner()
	d.Contract = 4
	if errs := Check(d); len(errs) > 0 {
		t.Fatalf("Check of contract 4: %v", errs)
	}
}

func TestCheckNamesEachBrokenMachineRule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"too many machines", func(d *pluginpb.DescribeResponse) { d.Objects[0].Machines = 9 }, "machines must be 0 to 8"},
		{"guest without machines", func(d *pluginpb.DescribeResponse) { d.Objects[0].Machines = 0 }, "needs a kind that owns machines"},
		{"parks", func(d *pluginpb.DescribeResponse) {
			d.SiteWide, d.Objects[0].Tenant, d.Objects[0].Park = false, false, &pluginpb.Park{}
		}, "owns no machine"},
		{"step name", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Steps[0].Name = "Setup" }, "unique name"},
		{"step twice", func(d *pluginpb.DescribeResponse) {
			d.Objects[0].Guest.Steps = append(d.Objects[0].Guest.Steps, d.Objects[0].Guest.Steps[0])
		}, "unique name"},
		{"relative command", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Steps[0].Command[0] = "apt-get" }, "absolute path"},
		{"empty command", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Steps[0].Command = nil }, "absolute path"},
		{"long argument", func(d *pluginpb.DescribeResponse) {
			d.Objects[0].Guest.Steps[0].Command[1] = strings.Repeat("x", MaxStepArg+1)
		}, "at most 1024 bytes"},
		{"root path", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "/" }, "guest path"},
		{"relative path", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "etc/nginx" }, "guest path"},
		{"dot dot", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "/etc/../root" }, "guest path"},
		{"carrel's directory", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "/etc/carrel" }, "guest path"},
		{"inside carrel's directory", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "/var/lib/carrel/plugin" }, "guest path"},
		{"above carrel's directory", func(d *pluginpb.DescribeResponse) { d.Objects[0].Guest.Paths[0] = "/usr/local/lib" }, "guest path"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := owner()
			c.change(d)
			errs := Check(d)
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", errs, c.want)
		})
	}
}

// sized is siteWide with revision 6: a tag charged by its size, refreshed
// on a schedule of the tenant kind.
func sized() *pluginpb.DescribeResponse {
	d := siteWide()
	d.Objects[0].Charges[0].Param = "gb"
	d.Operations[0].ParamsSchema = `{"type":"object","properties":{"tag":{"type":"string"},"gb":{"type":"integer"}},"required":["tag","gb"]}`
	d.Operations = append(d.Operations, &pluginpb.OperationType{
		Name: "refresh", Member: true, ObjectKind: "tag", ObjectEffect: "use", ObjectParam: "tag",
		ParamsSchema: `{"type":"object","properties":{"tag":{"type":"string"}},"required":["tag"]}`,
	})
	d.Objects[0].Schedule = &pluginpb.Schedule{Operation: "refresh", IntervalHours: 1}
	return d
}

func TestRevision6BreaksNoRule(t *testing.T) {
	if errs := Check(sized()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	d := sized()
	d.Contract = 5
	if errs := Check(d); len(errs) > 0 {
		t.Fatalf("Check of contract 5: %v", errs)
	}
}

func TestCheckNamesEachBrokenRevision6Rule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"param with per", func(d *pluginpb.DescribeResponse) {
			d.Objects[0].Tenant, d.SiteWide = false, false
			d.Objects[0].Charges[0].Per = "cpu"
		}, "not with per"},
		{"param name", func(d *pluginpb.DescribeResponse) { d.Objects[0].Charges[0].Param = "Size GB" }, "1 to 32 of a-z"},
		{"create without param", func(d *pluginpb.DescribeResponse) {
			d.Operations[0].ParamsSchema = `{"type":"object","properties":{"tag":{"type":"string"}},"required":["tag"]}`
		}, "must require it as an integer"},
		{"param a string", func(d *pluginpb.DescribeResponse) {
			d.Operations[0].ParamsSchema = `{"type":"object","properties":{"tag":{"type":"string"},"gb":{"type":"string"}},"required":["tag","gb"]}`
		}, "must require it as an integer"},
		{"tenant schedule needs more", func(d *pluginpb.DescribeResponse) {
			d.Operations[2].ParamsSchema = `{"type":"object","properties":{"tag":{"type":"string"},"machine":{"type":"string"}},"required":["tag","machine"]}`
		}, "which a scheduled run does not give"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := sized()
			c.change(d)
			errs := Check(d)
			for _, e := range errs {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", errs, c.want)
		})
	}
}

// parker is a plugin that parks machines (revision 7), as the freeze plugin
// declares it: its quota dimension is one Carrel counts, which only a plugin
// that parks may declare.
func parker() *pluginpb.DescribeResponse {
	op := func(name, effect string) *pluginpb.OperationType {
		o := &pluginpb.OperationType{Name: name, ParamsSchema: `{"type":"object"}`}
		if effect != "" {
			o.ObjectKind, o.ObjectEffect, o.ObjectParam = "frozen", effect, "machine"
		}
		return o
	}
	return &pluginpb.DescribeResponse{Name: "keeper", Version: "1.0.0", Contract: 1,
		Quota: []*pluginpb.QuotaDimension{{Name: "frozen_gb", DefaultLimit: 200, Unit: "GiB"}},
		Objects: []*pluginpb.ObjectKind{{Name: "frozen",
			Park: &pluginpb.Park{Park: "freeze", Restore: "thaw", Discard: "frozen-delete", Sweep: "backup-sweep"}}},
		Operations: []*pluginpb.OperationType{op("freeze", "create"), op("thaw", "delete"), op("frozen-delete", ""), op("backup-sweep", "")}}
}

func TestAPluginThatParksBreaksNoRule(t *testing.T) {
	if !Parks(parker()) {
		t.Fatal("Parks is false for a kind with park")
	}
	if errs := Check(parker()); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	if Parks(good()) {
		t.Fatal("Parks is true for a plugin with no park")
	}
}

func TestCheckNamesEachBrokenParkRule(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*pluginpb.DescribeResponse)
		want   string
	}{
		{"unknown operation", func(d *pluginpb.DescribeResponse) { d.Objects[0].Park.Sweep = "sweep" }, `sweep names "sweep"`},
		{"empty name", func(d *pluginpb.DescribeResponse) { d.Objects[0].Park.Discard = "" }, `discard names ""`},
		{"park deletes", func(d *pluginpb.DescribeResponse) { d.Operations[0].ObjectEffect = "delete" }, "park freeze must create"},
		{"restore of another kind", func(d *pluginpb.DescribeResponse) { d.Operations[1].ObjectKind = "other" }, "restore thaw must delete"},
		{"two kinds", func(d *pluginpb.DescribeResponse) {
			d.Objects = append(d.Objects, &pluginpb.ObjectKind{Name: "more", Park: d.Objects[0].Park})
		}, "more than one object kind parks"},
		{"disk", func(d *pluginpb.DescribeResponse) { d.Objects[0].Disk = true }, "takes no disk"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := parker()
			c.change(d)
			for _, e := range Check(d) {
				if strings.Contains(e.Error(), c.want) {
					return
				}
			}
			t.Fatalf("Check: %v, want an error with %q", Check(d), c.want)
		})
	}
}

// A freeze release from before revision 7 declares no park: it is checked
// as it was, so the registry that lists it stays valid.
func TestAFreezeReleaseWithoutParkIsCheckedAsBefore(t *testing.T) {
	d := parker()
	d.Name = "freeze"
	d.Objects[0].Park = nil
	if errs := Check(d); len(errs) > 0 {
		t.Fatalf("Check: %v", errs)
	}
	d.Name = "keeper"
	if errs := Check(d); len(errs) == 0 {
		t.Fatal("another plugin with Carrel's own dimension broke no rule")
	}
}
