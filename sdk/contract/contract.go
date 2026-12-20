// Package contract holds the rules of the plugin protocol that a plugin's
// Describe must follow, so that a plugin's own tests find what Carrel would
// refuse before the plugin reaches a node.
//
// Carrel applies the same rules when an agent reports a plugin. A plugin that
// breaks one is still reported, but the operation that breaks it is not a
// tool, and catalog_get lists it under left_out with the reason that Check
// returns here. spec/README.md has every rule in prose.
package contract

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/zyx-tw/carrel-plugins/sdk/pluginpb"
)

// Revision is the protocol revision this SDK speaks. A plugin built with it
// sets DescribeResponse.contract to Revision.
const Revision = 7

// Revisions are the revisions an agent accepts. Revision 2 adds ReportUsage
// and monthly quota periods; revision 3 adds schedules and per-site
// dimensions; revision 4 adds site-wide plugins and tenant object kinds;
// revision 5 adds machines an object owns, the guest channel and requests;
// revision 6 adds charges by a parameter, schedules on tenant kinds, the
// caller's tenant, requests of site-wide plugins, database machines and
// connections; revision 7 adds park, which takes the place of the freeze
// plugin's gone kind and its reserved name. Revision 1 stays accepted while
// plugins in use declare it. The fields of revisions 3 to 7 need no contract
// of their own: an agent that does not know them drops them.
var Revisions = []uint32{1, 2, 3, 4, 5, 6, 7}

// MaxScheduleHours bounds a schedule's interval_hours.
const MaxScheduleHours = 720

// Bounds of revision 5: machines an object owns and its guest channel.
const (
	// MaxMachines bounds ObjectKind.machines.
	MaxMachines = 8
	// MaxGuestSteps and MaxGuestPaths bound a guest channel.
	MaxGuestSteps = 16
	MaxGuestPaths = 8
	// MaxStepArgs bounds a step's argv, and MaxStepArg one item of it, in
	// bytes.
	MaxStepArgs = 32
	MaxStepArg  = 1 << 10
	// MaxGuestPath bounds a declared path, in bytes.
	MaxGuestPath = 256
	// MaxOpenRequests bounds the requests of a run open at once, and
	// MaxRequests all the requests of a run.
	MaxOpenRequests = 8
	MaxRequests     = 32
	// MaxRequestArgs bounds a request's args, in bytes.
	MaxRequestArgs = 64 << 10
)

// RequestKinds are the kinds of Request a plugin may make.
var RequestKinds = []string{"machine_create", "machine_delete", "guest", "connection"}

// Role is the form of a connection request's role, before Carrel checks
// that it starts with the caller's tenant and "_".
var Role = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// Param is the form of the parameter a charge is counted by.
var Param = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// RequestID is the form of a request's id.
var RequestID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// CarrelGuestPaths are the guest directories Carrel keeps for itself. A
// plugin may not declare one, or one inside one: a file there could change
// what the guest runs.
var CarrelGuestPaths = []string{"/etc/carrel", "/usr/local/lib/carrel", "/var/lib/carrel"}

// Bounds on what a plugin may declare.
const (
	MaxOperations = 16
	// MaxKinds bounds a plugin's quota dimensions and object kinds, and an
	// object kind's charges.
	MaxKinds = 8
	// MaxSchema bounds one operation's params_schema, in bytes.
	MaxSchema = 8 << 10
	// MaxOutputColumns bounds an operation's output_columns.
	MaxOutputColumns = 12
	// MaxText bounds a version, a description or a reason, in bytes.
	MaxText = 1 << 10
	// MaxQuotaTitle bounds a dimension's title, in characters.
	MaxQuotaTitle = 40
)

var (
	// Name is the form of a plugin's name, an operation's name, an object
	// kind's name and a toolset.
	Name = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	// Dimension is the form of a quota dimension's name.
	Dimension = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	// Version is the SemVer form of a plugin's version.
	Version = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
)

// Envelope are the parameters every tool takes from Carrel. A plugin's
// schema may not declare them.
var Envelope = []string{"tenant", "idempotency_key", "dry_run", "detail", "wait_seconds"}

// Effects are the values of object_effect.
var Effects = []string{"create", "delete", "use", "list"}

// Holds are what an object may block its machine from.
var Holds = []string{"freeze", "migrate", "backfill", "delete", "resize"}

// Per are the facts of a machine a charge may be multiplied by.
var Per = []string{"", "cpu", "memory_mb", "disk_gb"}

// Periods are the periods a dimension may count in.
var Periods = []string{"", "month"}

// CarrelDimensions are the quota dimensions Carrel counts itself. A plugin
// may not declare one.
var CarrelDimensions = []string{"vcpu", "memory_mb", "disk_gb", "machines", "ips", "public_ports", "domains",
	"networks", "frozen_gb", "images_gb", "services", "service_gb"}

// ResultKeys are the keys of Carrel's own answer. An object kind may not be
// named so that its result keys (kind, kinds, kind_storage) are one of them.
var ResultKeys = []string{"ok", "error", "operation", "dry_run", "reserved", "resource_changes", "state",
	"plugin", "node", "task", "suggestions", "next_action", "object", "quota_after", "machine", "power_state",
	"power_state_restored", "downtime_expected", "delta", "quota_before", "limit_delta", "requirements", "ready_to_apply"}

// formerlyDriven is the plugin Carrel drove by its name before revision 7:
// its releases from before then declare no park, and are checked as before.
// It goes once the registry lists only freeze releases that declare park
// (zyx-tw/carrel#2044).
const formerlyDriven = "freeze"

// Parks says whether d declares a kind that parks machines (revision 7).
// Carrel drives such a plugin through tools of its own, machine_freeze and
// machine_thaw: none of its operations is a tool, so the rules of tools,
// quota and objects do not apply, only those of the park declaration.
func Parks(d *pluginpb.DescribeResponse) bool {
	for _, k := range d.GetObjects() {
		if k.GetPark() != nil {
			return true
		}
	}
	return false
}

// Check returns every rule d breaks, empty when Carrel accepts all of it.
func Check(d *pluginpb.DescribeResponse) []error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if !Name.MatchString(d.GetName()) {
		add("name %q must be 1 to 32 of a-z, 0-9 and -, starting with a letter", d.GetName())
	}
	if !Version.MatchString(d.GetVersion()) || wireLen(d.GetVersion()) > MaxText {
		add("version %q must be SemVer, such as 1.2.0", d.GetVersion())
	}
	if !slices.Contains(Revisions, d.GetContract()) {
		add("contract %d is not a revision agents accept (%v)", d.GetContract(), Revisions)
	}
	if Parks(d) {
		for _, msg := range checkPark(d) {
			add("park: %s", msg)
		}
		return errs
	}
	if d.GetName() == formerlyDriven {
		return errs
	}
	if len(d.GetOperations()) > MaxOperations {
		add("more than %d operations", MaxOperations)
	}
	if len(d.GetQuota()) > MaxKinds || len(d.GetObjects()) > MaxKinds {
		add("more than %d quota dimensions or object kinds", MaxKinds)
	}
	for _, q := range d.GetQuota() {
		if msg := checkDimension(q); msg != "" {
			add("quota dimension %s: %s", q.GetName(), msg)
		}
	}
	scheduled := 0
	for _, k := range d.GetObjects() {
		if msg := checkKind(d, k); msg != "" {
			add("object kind %s: %s", k.GetName(), msg)
		}
		if k.GetSchedule() != nil {
			scheduled++
			if msg := checkSchedule(d, k); msg != "" {
				add("object kind %s: schedule: %s", k.GetName(), msg)
			}
		}
	}
	if scheduled > 1 {
		add("more than one object kind has a schedule")
	}
	seen := map[string]bool{}
	for _, op := range d.GetOperations() {
		if seen[op.GetName()] {
			add("operation %s is declared twice", op.GetName())
		}
		seen[op.GetName()] = true
		for _, msg := range checkOperation(d, op) {
			add("operation %s: %s", op.GetName(), msg)
		}
	}
	return errs
}

// checkPark says what is wrong with a park declaration: one kind declares
// it, names 4 operations the plugin declares, and its park and restore act
// on that kind as its create and its delete.
func checkPark(d *pluginpb.DescribeResponse) []string {
	var out []string
	var kind *pluginpb.ObjectKind
	for _, k := range d.GetObjects() {
		if k.GetPark() == nil {
			continue
		}
		if kind != nil {
			out = append(out, "more than one object kind parks")
			continue
		}
		kind = k
		if !Name.MatchString(k.GetName()) {
			out = append(out, fmt.Sprintf("kind %q must be 1 to 32 of a-z, 0-9 and -", k.GetName()))
		}
		if k.GetTenant() || k.GetDisk() || k.GetMachines() > 0 || k.GetGuest() != nil || k.GetSchedule() != nil {
			out = append(out, fmt.Sprintf("kind %s parks machines, so it is no tenant kind, takes no disk, owns no machine and has no schedule", k.GetName()))
		}
	}
	ops := map[string]*pluginpb.OperationType{}
	for _, op := range d.GetOperations() {
		ops[op.GetName()] = op
	}
	p := kind.GetPark()
	for _, role := range []struct{ name, op, effect string }{
		{"park", p.GetPark(), "create"}, {"restore", p.GetRestore(), "delete"}, {"discard", p.GetDiscard(), ""}, {"sweep", p.GetSweep(), ""},
	} {
		op := ops[role.op]
		switch {
		case op == nil:
			out = append(out, fmt.Sprintf("%s names %q, not an operation of the plugin", role.name, role.op))
		case role.effect != "" && (op.GetObjectKind() != kind.GetName() || op.GetObjectEffect() != role.effect):
			out = append(out, fmt.Sprintf("%s %s must %s an object of kind %s", role.name, role.op, role.effect, kind.GetName()))
		}
	}
	return out
}

func checkDimension(q *pluginpb.QuotaDimension) string {
	switch {
	case !Dimension.MatchString(q.GetName()):
		return "the name must be 1 to 32 of a-z, 0-9 and _, starting with a letter"
	case slices.Contains(CarrelDimensions, q.GetName()):
		return "Carrel counts this dimension itself"
	case !finite(q.GetDefaultLimit()):
		return "default_limit must be a finite number, 0 or more"
	case wireLen(q.GetUnit()) > 16:
		return "unit must be 16 bytes or fewer"
	case !slices.Contains(Periods, q.GetPeriod()):
		return fmt.Sprintf("period must be empty or month, not %q", q.GetPeriod())
	case q.GetPeriod() != "" && q.GetMeasured():
		return "a measured dimension counts what disks hold now and has no period"
	case q.GetPeriodTimeZone() != "" && q.GetPeriod() == "":
		return "period_time_zone needs a period"
	case q.GetTitle() != "" && !title(q.GetTitle()):
		return fmt.Sprintf("title must be at most %d characters of printable text", MaxQuotaTitle)
	}
	if z := q.GetPeriodTimeZone(); z != "" {
		if _, err := time.LoadLocation(z); err != nil || z == "Local" || wireLen(z) > 64 {
			return fmt.Sprintf("period_time_zone %q is not an IANA zone such as UTC or Asia/Taipei", z)
		}
	}
	return ""
}

func checkKind(d *pluginpb.DescribeResponse, k *pluginpb.ObjectKind) string {
	if !Name.MatchString(k.GetName()) {
		return "the name must be 1 to 32 of a-z, 0-9 and -, starting with a letter"
	}
	if len(k.GetCharges()) > MaxKinds {
		return fmt.Sprintf("more than %d charges", MaxKinds)
	}
	for _, key := range []string{k.GetName(), k.GetName() + "s", k.GetName() + "_storage"} {
		if slices.Contains(ResultKeys, key) {
			return fmt.Sprintf("it would name the result key %s, which is Carrel's", key)
		}
	}
	for _, h := range k.GetHolds() {
		if !slices.Contains(Holds, h) {
			return fmt.Sprintf("it holds %q, not one of %s", h, strings.Join(Holds, ", "))
		}
	}
	if k.GetTenant() {
		if msg := checkTenantKind(d, k); msg != "" {
			return msg
		}
	}
	if msg := checkMachines(k); msg != "" {
		return msg
	}
	dims := map[string]*pluginpb.QuotaDimension{}
	for _, q := range d.GetQuota() {
		dims[q.GetName()] = q
	}
	for _, c := range k.GetCharges() {
		q, ok := dims[c.GetDimension()]
		switch {
		case !ok:
			return fmt.Sprintf("it charges %s, which the plugin does not declare", c.GetDimension())
		case !finite(c.GetAmount()):
			return fmt.Sprintf("it charges %s an amount that is not finite and 0 or more", c.GetDimension())
		case c.GetParam() != "" && (c.GetPer() != "" || !Param.MatchString(c.GetParam())):
			return fmt.Sprintf("it charges %s by param %q, which must be 1 to 32 of a-z, 0-9 and _, and not with per", c.GetDimension(), c.GetParam())
		case c.GetParam() != "" && q.GetMeasured():
			return fmt.Sprintf("it charges the measured dimension %s by a parameter", c.GetDimension())
		case !slices.Contains(Per, c.GetPer()):
			return fmt.Sprintf("it charges per %q, not cpu, memory_mb or disk_gb", c.GetPer())
		case q.GetMeasured() && (!k.GetDisk() || c.GetPer() != "disk_gb"):
			return fmt.Sprintf("it charges the measured dimension %s other than per disk_gb of a disk", c.GetDimension())
		}
	}
	return ""
}

// checkTenantKind says what is wrong with a kind whose objects belong to the
// tenant, or "". Such an object has no machine to hold, to charge by or to
// keep on a node's disk, and its state must be the same on every node.
func checkTenantKind(d *pluginpb.DescribeResponse, k *pluginpb.ObjectKind) string {
	switch {
	case !d.GetSiteWide():
		return "a tenant kind needs a site_wide plugin"
	case len(k.GetHolds()) > 0:
		return "a tenant kind holds no machine, so it declares no holds"
	case k.GetDisk() || k.GetPark() != nil:
		return "a tenant kind neither takes disk nor parks"
	}
	for _, c := range k.GetCharges() {
		if c.GetPer() != "" {
			return fmt.Sprintf("a tenant kind charges %s per no machine fact", c.GetDimension())
		}
	}
	return ""
}

// checkMachines says what is wrong with the machines a kind owns and its
// guest channel, or "".
func checkMachines(k *pluginpb.ObjectKind) string {
	g := k.GetGuest()
	switch {
	case k.GetMachines() > MaxMachines:
		return fmt.Sprintf("machines must be 0 to %d", MaxMachines)
	case k.GetMachines() > 0 && k.GetPark() != nil:
		return "a kind that parks owns no machine"
	case g != nil && k.GetMachines() == 0:
		return "a guest channel needs a kind that owns machines"
	case g == nil:
		return ""
	case len(g.GetSteps()) > MaxGuestSteps || len(g.GetPaths()) > MaxGuestPaths:
		return fmt.Sprintf("a guest channel has at most %d steps and %d paths", MaxGuestSteps, MaxGuestPaths)
	}
	seen := map[string]bool{}
	for _, st := range g.GetSteps() {
		if !Name.MatchString(st.GetName()) || seen[st.GetName()] {
			return fmt.Sprintf("guest step %q must be a unique name of a-z, 0-9 and -", st.GetName())
		}
		seen[st.GetName()] = true
		cmd := st.GetCommand()
		if len(cmd) == 0 || len(cmd) > MaxStepArgs || !strings.HasPrefix(cmd[0], "/") {
			return fmt.Sprintf("guest step %s: the command is 1 to %d items, starting with an absolute path", st.GetName(), MaxStepArgs)
		}
		for _, a := range cmd {
			if len(a) > MaxStepArg || !utf8.ValidString(a) || strings.ContainsRune(a, 0) {
				return fmt.Sprintf("guest step %s: each item of the command is text of at most %d bytes", st.GetName(), MaxStepArg)
			}
		}
	}
	for _, p := range g.GetPaths() {
		if !GuestPath(p) {
			return fmt.Sprintf("guest path %q must be an absolute, clean directory other than / and outside %s", p, strings.Join(CarrelGuestPaths, ", "))
		}
	}
	return ""
}

// GuestPath says whether p may be a declared guest path: absolute, clean,
// not / and not inside a directory Carrel keeps for itself.
func GuestPath(p string) bool {
	if len(p) > MaxGuestPath || !strings.HasPrefix(p, "/") || p == "/" || strings.HasSuffix(p, "/") ||
		!utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	for _, part := range strings.Split(p[1:], "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	for _, c := range CarrelGuestPaths {
		if p == c || strings.HasPrefix(p, c+"/") || strings.HasPrefix(c, p+"/") {
			return false
		}
	}
	return true
}

// tenantKind says whether name is a tenant kind of d.
func tenantKind(d *pluginpb.DescribeResponse, name string) bool {
	return slices.ContainsFunc(d.GetObjects(), func(k *pluginpb.ObjectKind) bool { return k.GetName() == name && k.GetTenant() })
}

// checkSchedule says what is wrong with the schedule of kind k, or "".
// Carrel starts the operation itself, with the machine and the object's
// name only, so it has to be a member's use of an object of k that needs
// nothing more.
func checkSchedule(d *pluginpb.DescribeResponse, k *pluginpb.ObjectKind) string {
	sc := k.GetSchedule()
	if sc.GetIntervalHours() < 1 || sc.GetIntervalHours() > MaxScheduleHours {
		return fmt.Sprintf("interval_hours must be 1 to %d", MaxScheduleHours)
	}
	i := slices.IndexFunc(d.GetOperations(), func(op *pluginpb.OperationType) bool { return op.GetName() == sc.GetOperation() })
	if i < 0 {
		return fmt.Sprintf("operation %q is not one the plugin declares", sc.GetOperation())
	}
	op := d.GetOperations()[i]
	if op.GetObjectKind() != k.GetName() || op.GetObjectEffect() != "use" || !op.GetMember() || op.GetConfirm() {
		return fmt.Sprintf("operation %s must be a member operation that uses an object of kind %s, with no confirm", op.GetName(), k.GetName())
	}
	var raw map[string]any
	if json.Unmarshal([]byte(op.GetParamsSchema()), &raw) != nil {
		return ""
	}
	required, _ := raw["required"].([]any)
	for _, r := range required {
		if (r != "machine" || k.GetTenant()) && r != op.GetObjectParam() {
			return fmt.Sprintf("operation %s requires %v, which a scheduled run does not give", op.GetName(), r)
		}
	}
	return ""
}

// schemaOf is an operation's params_schema as a JSON object, with its
// properties and required list.
type schemaOf struct {
	props    map[string]any
	required []any
}

func (s schemaOf) requires(name string) bool {
	_, ok := s.props[name]
	return ok && slices.Contains(s.required, any(name))
}

func (s schemaOf) requiredInteger(name string) bool {
	p, _ := s.props[name].(map[string]any)
	return p != nil && p["type"] == "integer" && s.requires(name)
}

// kindCharges are the charges of the kind of d named name.
func kindCharges(d *pluginpb.DescribeResponse, name string) []*pluginpb.Charge {
	for _, k := range d.GetObjects() {
		if k.GetName() == name {
			return k.GetCharges()
		}
	}
	return nil
}

func (s schemaOf) requiredString(name string) bool {
	p, _ := s.props[name].(map[string]any)
	return p != nil && p["type"] == "string" && s.requires(name)
}

func checkOperation(d *pluginpb.DescribeResponse, op *pluginpb.OperationType) []string {
	var out []string
	if !Name.MatchString(op.GetName()) {
		out = append(out, "the name must be 1 to 32 of a-z, 0-9 and -, starting with a letter")
	}
	if wireLen(op.GetDescription()) > MaxText {
		out = append(out, fmt.Sprintf("the description is over %d bytes", MaxText))
	}
	if op.GetToolset() != "" && !Name.MatchString(op.GetToolset()) {
		out = append(out, fmt.Sprintf("toolset %q is not of a-z, 0-9 and -", op.GetToolset()))
	}
	if len(op.GetOutputColumns()) > MaxOutputColumns {
		out = append(out, fmt.Sprintf("more than %d output_columns", MaxOutputColumns))
	}
	var raw map[string]any
	if len(op.GetParamsSchema()) > MaxSchema || json.Unmarshal([]byte(op.GetParamsSchema()), &raw) != nil || raw["type"] != "object" {
		return append(out, fmt.Sprintf(`params_schema must be a JSON object schema with type "object", at most %d bytes`, MaxSchema))
	}
	s := schemaOf{}
	s.props, _ = raw["properties"].(map[string]any)
	s.required, _ = raw["required"].([]any)
	for _, k := range Envelope {
		if _, ok := s.props[k]; ok {
			out = append(out, fmt.Sprintf("params_schema declares %q, which every tool takes from Carrel", k))
		}
	}
	if err := compile(op.GetParamsSchema()); err != nil {
		out = append(out, "params_schema does not compile: "+err.Error())
	}
	if op.GetMember() && !d.GetSiteWide() && !s.requires("machine") {
		out = append(out, `a member operation must require a top-level "machine", unless the plugin is site_wide`)
	}
	if op.GetRewinds() && !op.GetStopped() {
		out = append(out, "an operation that rewinds the disk must also declare stopped")
	}
	if op.GetStopped() && op.GetReadOnly() {
		out = append(out, "a read_only operation cannot stop the machine")
	}
	if op.GetStopped() && !s.requires("machine") {
		out = append(out, `an operation that stops the machine must require a top-level "machine"`)
	}
	return append(out, checkObject(d, op, s)...)
}

func checkObject(d *pluginpb.DescribeResponse, op *pluginpb.OperationType, s schemaOf) []string {
	if op.GetObjectKind() == "" && op.GetObjectEffect() == "" && op.GetObjectParam() == "" {
		return nil
	}
	known := slices.ContainsFunc(d.GetObjects(), func(k *pluginpb.ObjectKind) bool { return k.GetName() == op.GetObjectKind() })
	var out []string
	switch {
	case !known:
		out = append(out, fmt.Sprintf("object kind %q is not one the plugin declares", op.GetObjectKind()))
	case !slices.Contains(Effects, op.GetObjectEffect()):
		out = append(out, fmt.Sprintf("object effect %q is not create, delete, use or list", op.GetObjectEffect()))
	case op.GetReadOnly() && op.GetObjectEffect() != "use" && op.GetObjectEffect() != "list":
		out = append(out, "a read_only operation cannot create or delete an object")
	}
	if op.GetConfirm() && (op.GetObjectParam() == "" || !s.requiredString("confirm")) {
		out = append(out, `an operation that asks to confirm must name its object and require a string "confirm"`)
	}
	if op.GetObjectEffect() == "list" {
		if !op.GetReadOnly() || op.GetObjectParam() != "" || op.GetRewinds() || op.GetStopped() {
			out = append(out, "a list of objects is read_only and names no object_param")
		}
	} else if op.GetObjectParam() == "machine" || !s.requiredString(op.GetObjectParam()) {
		out = append(out, fmt.Sprintf("object_param %q must be a required string parameter other than machine", op.GetObjectParam()))
	}
	if op.GetObjectEffect() == "create" {
		for _, c := range kindCharges(d, op.GetObjectKind()) {
			if c.GetParam() != "" && !s.requiredInteger(c.GetParam()) {
				out = append(out, fmt.Sprintf("object kind %s charges by %q, so a create must require it as an integer", op.GetObjectKind(), c.GetParam()))
			}
		}
	}
	if tenantKind(d, op.GetObjectKind()) {
		if op.GetStopped() || op.GetRewinds() {
			out = append(out, "an operation on a tenant kind cannot stop the machine or rewind its disk")
		}
	} else if !s.requires("machine") {
		out = append(out, `an operation on an object must require a top-level "machine"`)
	}
	return out
}

// denyLoader refuses every $ref outside the schema: Carrel compiles a plugin
// schema without reading files or URLs.
type denyLoader struct{}

func (denyLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("a plugin schema may not refer to %s", url)
}

func compile(schema string) error {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(denyLoader{})
	if err := c.AddResource("plugin.json", doc); err != nil {
		return err
	}
	_, err = c.Compile("plugin.json")
	return err
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }

func title(s string) bool {
	s = strings.TrimSpace(s)
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= MaxQuotaTitle && !strings.ContainsFunc(s, unicode.IsControl)
}

// wireLen is the length of s as JSON carries it, quotes left out.
func wireLen(s string) int {
	b, _ := json.Marshal(s)
	return len(b) - 2
}
