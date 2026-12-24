package privacy

// metaBuilder is the concrete carrier for the structured metadata attached to
// privacy domain validation errors. Only attributes explicitly set are
// materialized by Meta, so each validation site keeps the exact key set and the
// original Go dynamic value types of the former ad-hoc map literal; keys that
// were absent from a site stay absent from the resulting map and JSON body.
type metaBuilder struct {
	field string

	hasValue bool
	value    any

	hasAllowed bool
	allowed    []string

	hasTransition bool
	transition    string

	hasCategory bool
	category    string

	hasLegalBasis bool
	legalBasis    string
}

func newMeta(field string) *metaBuilder {
	return &metaBuilder{field: field}
}

// Value records the offending scalar. It stays `any` at this single boundary
// because callers pass both strings (subject/state codes) and ints (versions);
// the assigned value keeps its concrete dynamic type.
func (b *metaBuilder) Value(value any) *metaBuilder {
	b.hasValue = true
	b.value = value
	return b
}

func (b *metaBuilder) Allowed(allowed []string) *metaBuilder {
	b.hasAllowed = true
	b.allowed = allowed
	return b
}

func (b *metaBuilder) Transition(transition string) *metaBuilder {
	b.hasTransition = true
	b.transition = transition
	return b
}

func (b *metaBuilder) Category(category string) *metaBuilder {
	b.hasCategory = true
	b.category = category
	return b
}

func (b *metaBuilder) LegalBasis(legalBasis string) *metaBuilder {
	b.hasLegalBasis = true
	b.legalBasis = legalBasis
	return b
}

// Meta materializes the metadata map at the apperrors boundary.
func (b *metaBuilder) Meta() map[string]any {
	meta := map[string]any{"field": b.field}
	if b.hasValue {
		meta["value"] = b.value
	}
	if b.hasAllowed {
		meta["allowed"] = b.allowed
	}
	if b.hasTransition {
		meta["transition"] = b.transition
	}
	if b.hasCategory {
		meta["category"] = b.category
	}
	if b.hasLegalBasis {
		meta["legalBasis"] = b.legalBasis
	}
	return meta
}
