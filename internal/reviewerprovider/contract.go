// Package reviewerprovider is the boundary between the review engine and the
// host that runs a reviewer model: the role contracts, the runtime registry,
// the invocation carrier and the Claude adapter.
package reviewerprovider

import "fmt"

// Role names a reviewer role.
type Role string

const (
	RoleLens              Role = "lens"
	RoleRefuter           Role = "refuter"
	RoleTargetedValidator Role = "targeted-validator"
)

// TransportCapability is the capability every role requires from a host.
const TransportCapability = "lsh.provider-transport/v1"

// resultLimit is the largest raw reviewer output, in bytes, a role accepts.
const resultLimit = 4 << 20

// Contract describes one reviewer role: the schemas of its request and
// result, where its result is stored, what the host must support, the
// instruction that opens its prompt and the output size limit.
type Contract struct {
	ID                   string
	Role                 Role
	RequestSchemaID      string
	ResultSchemaID       string
	ResultSchema         []byte
	StorageSlot          string
	RequiredCapabilities []string
	PromptInstruction    string
	ResultLimit          int
}

// roleDefinition holds the per-role values of a Contract; the remaining
// fields are the same for every role.
type roleDefinition struct {
	role            Role
	requestSchemaID string
	resultSchemaID  string
	resultSchema    string
	storageSlot     string
	instruction     string
}

var roleDefinitions = []roleDefinition{
	{
		role:            RoleLens,
		requestSchemaID: "lsh.review-lens-context/v1",
		resultSchemaID:  "https://lsh.dev/schema/review/reviewer/v1",
		resultSchema:    LensResultSchema,
		storageSlot:     "selected-lens",
	},
	{
		role:            RoleRefuter,
		requestSchemaID: "lsh.review-provider-refuter-request/v1",
		resultSchemaID:  "https://lsh.dev/schema/review/refuter/v1",
		resultSchema:    RefuterResultSchema,
		storageSlot:     "transaction-refuter-batch",
		instruction:     refuterInstruction,
	},
	{
		role:            RoleTargetedValidator,
		requestSchemaID: "lsh.review-targeted-validation-request/v1",
		resultSchemaID:  "https://lsh.dev/schema/review/validator/v1",
		resultSchema:    TargetedValidatorResultSchema,
		storageSlot:     "correction-targeted-validator",
		instruction:     targetedValidatorInstruction,
	},
}

// contract builds a Contract that shares no memory with the definition.
func (definition roleDefinition) contract() Contract {
	return Contract{
		ID:                   string(definition.role),
		Role:                 definition.role,
		RequestSchemaID:      definition.requestSchemaID,
		ResultSchemaID:       definition.resultSchemaID,
		ResultSchema:         []byte(definition.resultSchema),
		StorageSlot:          definition.storageSlot,
		RequiredCapabilities: []string{TransportCapability},
		PromptInstruction:    definition.instruction,
		ResultLimit:          resultLimit,
	}
}

// Contracts returns the contract of every role, in a fixed order. Each call
// returns fresh copies.
func Contracts() []Contract {
	contracts := make([]Contract, 0, len(roleDefinitions))
	for _, definition := range roleDefinitions {
		contracts = append(contracts, definition.contract())
	}
	return contracts
}

// ContractFor returns the contract of one role.
func ContractFor(role Role) (Contract, error) {
	for _, contract := range Contracts() {
		if contract.Role == role {
			return contract, nil
		}
	}
	return Contract{}, fmt.Errorf("unsupported reviewer provider role %q", role)
}
