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
