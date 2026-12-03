package jobs

// PlatformJobs lists the job and workflow types that run without a tenant, keyed "package.Type",
// each with its reason. An entry needs the tech lead's approval in the feature's architecture doc
// (BR-14). Every other job is a tenant job (AC-6.6). It is empty in F-001a.
var PlatformJobs = map[string]string{}
