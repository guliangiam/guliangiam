package users

// validationMeta is the concrete carrier for the structured metadata attached
// to user validation errors. Only attributes explicitly set through the chain
// are materialized by Meta, so every validation site keeps the exact key set
// and the original Go dynamic value types of the former ad-hoc map literal;
// keys absent from a site stay absent from the resulting map and JSON body.
type validationMeta struct {
	field    string
	hasField bool

	index    int
	hasIndex bool

	value    string
	hasValue bool

	format     string
	hasFormat  bool
	max        int
	hasMax     bool
	allowed    []string
	hasAllowed bool

	reason      string
	hasReason   bool
	expected    string
	hasExpected bool

	id            string
	hasID         bool
	methodType    string
	hasMethodType bool
	roleID        string
	hasRoleID     bool
	groupID       string
	hasGroupID    bool
}

func newValidationMeta() *validationMeta {
	return &validationMeta{}
}

func (b *validationMeta) Field(value string) *validationMeta {
	b.field = value
	b.hasField = true
	return b
}

func (b *validationMeta) Index(value int) *validationMeta {
	b.index = value
	b.hasIndex = true
	return b
}

func (b *validationMeta) Value(value string) *validationMeta {
	b.value = value
	b.hasValue = true
	return b
}

func (b *validationMeta) Format(value string) *validationMeta {
	b.format = value
	b.hasFormat = true
	return b
}

func (b *validationMeta) Max(value int) *validationMeta {
	b.max = value
	b.hasMax = true
	return b
}

func (b *validationMeta) Allowed(value []string) *validationMeta {
	b.allowed = value
	b.hasAllowed = true
	return b
}

func (b *validationMeta) Reason(value string) *validationMeta {
	b.reason = value
	b.hasReason = true
	return b
}

func (b *validationMeta) Expected(value string) *validationMeta {
	b.expected = value
	b.hasExpected = true
	return b
}

func (b *validationMeta) ID(value string) *validationMeta {
	b.id = value
	b.hasID = true
	return b
}

func (b *validationMeta) MethodType(value string) *validationMeta {
	b.methodType = value
	b.hasMethodType = true
	return b
}

func (b *validationMeta) RoleID(value string) *validationMeta {
	b.roleID = value
	b.hasRoleID = true
	return b
}

func (b *validationMeta) GroupID(value string) *validationMeta {
	b.groupID = value
	b.hasGroupID = true
	return b
}

// Meta materializes the metadata map at the apperrors boundary.
func (b *validationMeta) Meta() map[string]any {
	meta := map[string]any{}
	if b.hasField {
		meta[metaKeyField] = b.field
	}
	if b.hasIndex {
		meta[metaKeyIndex] = b.index
	}
	if b.hasValue {
		meta[metaKeyValue] = b.value
	}
	if b.hasFormat {
		meta[metaKeyFormat] = b.format
	}
	if b.hasMax {
		meta["max"] = b.max
	}
	if b.hasAllowed {
		meta["allowed"] = b.allowed
	}
	if b.hasReason {
		meta["reason"] = b.reason
	}
	if b.hasExpected {
		meta["expected"] = b.expected
	}
	if b.hasID {
		meta["id"] = b.id
	}
	if b.hasMethodType {
		meta["methodType"] = b.methodType
	}
	if b.hasRoleID {
		meta["roleId"] = b.roleID
	}
	if b.hasGroupID {
		meta["groupId"] = b.groupID
	}
	return meta
}
