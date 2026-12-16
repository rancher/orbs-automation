// Package v1alpha3 holds the types of the application config in two groups:
// graph.gero/v1alpha3 for Project, Stream, Artifact, Holding, RancherLines and
// Teams, and mechanics.gero/v1alpha3 for Edit (docs/design/GRAPH_AND_MECHANICS.md).
// They are small kinds that share one envelope and point at each other by name
// under refs.
// The shapes are specified in docs/design/CONFIG_SCHEMA.md. The package decodes
// documents into those types and checks nothing else: defaults, rules inside one
// kind and rules across documents are added in their own steps.
//
// The envelope and the decoding are shared by every version, in
// internal/apis/meta; this package defines its kinds and registers them.
//
// The older apiVersions, gero/v1alpha1 and gero/v1alpha2, are gone: a document
// of either is refused.
package v1alpha3
