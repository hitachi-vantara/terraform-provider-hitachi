package terraform

import (
	"context"
	"sync"

	impl "terraform-provider-hitachi/hitachi/terraform/impl"
	schemaimpl "terraform-provider-hitachi/hitachi/terraform/schema"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Mutex to prevent concurrent server HBA/path operations
var syncServerMultiOperation = &sync.Mutex{}

// ------------------- Server HBAs Resource -------------------

func ResourceAdminServerHba() *schema.Resource {
	return &schema.Resource{
		Description:   "Manage HBAs for one or more VSP One servers. When a single server is specified it uses the single-server API; when multiple servers are specified it automatically uses the bulk API.",
		CreateContext: resourceAdminServerHbaCreate,
		ReadContext:   resourceAdminServerHbaRead,
		DeleteContext: resourceAdminServerHbaDelete,
		Schema:        schemaimpl.ResourceAdminServerHbaSchema(),
	}
}

func resourceAdminServerHbaCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	syncServerMultiOperation.Lock()
	defer syncServerMultiOperation.Unlock()

	return impl.ResourceAdminServerHbaCreate(d)
}

func resourceAdminServerHbaRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServerHbaRead(d)
}

func resourceAdminServerHbaDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	syncServerMultiOperation.Lock()
	defer syncServerMultiOperation.Unlock()

	return impl.ResourceAdminServerHbaDelete(d)
}

// ------------------- Server Paths Resource -------------------

func ResourceAdminServerPath() *schema.Resource {
	return &schema.Resource{
		Description:   "Manage paths for one or more VSP One servers. When a single server is specified it uses the single-server API; when multiple servers are specified it automatically uses the bulk API.",
		CreateContext: resourceAdminServerPathCreate,
		ReadContext:   resourceAdminServerPathRead,
		DeleteContext: resourceAdminServerPathDelete,
		Schema:        schemaimpl.ResourceAdminServerPathSchema(),
	}
}

func resourceAdminServerPathCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	syncServerMultiOperation.Lock()
	defer syncServerMultiOperation.Unlock()

	return impl.ResourceAdminServerPathCreate(d)
}

func resourceAdminServerPathRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return impl.ResourceAdminServerPathRead(d)
}

func resourceAdminServerPathDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	syncServerMultiOperation.Lock()
	defer syncServerMultiOperation.Unlock()

	return impl.ResourceAdminServerPathDelete(d)
}
