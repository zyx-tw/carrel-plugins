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
