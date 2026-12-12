// Copyright TrueNAS 2026
// SPDX-License-Identifier: MPL-2.0

package filesystem_directory

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/truenas/terraform-provider-truenas/internal/client"
	"github.com/truenas/terraform-provider-truenas/internal/listing"
	"github.com/truenas/terraform-provider-truenas/internal/normalize"
)

var _ resource.Resource = &FilesystemDirectoryResource{}
var _ resource.ResourceWithImportState = &FilesystemDirectoryResource{}
var _ resource.ResourceWithIdentity = &FilesystemDirectoryResource{}

// FilesystemDirectoryResource implements the truenas_filesystem_directory
// resource.
//
// filesystem.mkdir (FILESYSTEM_DATA_WRITE) makes one directory, not its
// parents, and fails with EEXIST when the path exists, so Create stats the
// path first and adopts a directory that is already there. filesystem.stat
// reads it back; a missing path is ENOENT (client.IsNotFound). There is no
// public method that removes a directory, so Delete only forgets it.
type FilesystemDirectoryResource struct{ client *client.Client }

// NewResource returns a new instance of FilesystemDirectoryResource.
func NewResource() resource.Resource { return &FilesystemDirectoryResource{} }

func (r *FilesystemDirectoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_filesystem_directory"
}

func (r *FilesystemDirectoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = resourceSchema()
}

func (r *FilesystemDirectoryResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = listing.StringIDIdentitySchema()
}

func (r *FilesystemDirectoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *FilesystemDirectoryResource) stat(ctx context.Context, p string) (*fsStatAPI, error) {
	raw, err := r.client.CallRead(ctx, "filesystem.stat", p)
	if err != nil {
		return nil, err
	}
	var st fsStatAPI
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("parse filesystem.stat response: %w", err)
	}
	if st.Type != "" && st.Type != "DIRECTORY" {
		return nil, fmt.Errorf("%s is not a directory (filesystem.stat type %s)", p, st.Type)
	}
	return &st, nil
}

// setMode sets the directory's permission bits with filesystem.setperm when
// mode is set and differs from st's. Only the directory itself: recursive
// and traverse are off.
func (r *FilesystemDirectoryResource) setMode(ctx context.Context, p string, mode normalize.OctalMode, st *fsStatAPI) error {
	if !isSet(mode) {
		return nil
	}
	m, err := modeBits(mode)
	if err != nil {
		return err
	}
	if int64(m) == st.Mode&0o7777 {
		return nil
	}
	_, err = r.client.CallFilesystemMutation(ctx, "filesystem.setperm", map[string]any{
		"path":    p,
		"mode":    fmt.Sprintf("%o", m),
		"options": map[string]any{"recursive": false, "traverse": false},
	})
	if err != nil {
		return fmt.Errorf("filesystem.setperm: %w", err)
	}
	return nil
}

// ensure makes the directory, or adopts it when it is already there, and
// sets a configured mode. It returns the directory's stat afterwards.
func (r *FilesystemDirectoryResource) ensure(ctx context.Context, p string, mode normalize.OctalMode) (*fsStatAPI, error) {
	st, err := r.stat(ctx, p)
	switch {
	case err == nil:
		if err := r.setMode(ctx, p, mode, st); err != nil {
			return nil, err
		}
	case client.IsNotFound(err):
		params, err := mkdirParams(p, mode)
		if err != nil {
			return nil, err
		}
		if _, err := r.client.Call(ctx, "filesystem.mkdir", params); err != nil {
			return nil, fmt.Errorf("filesystem.mkdir: %w", err)
		}
	default:
		return nil, err
	}
	return r.stat(ctx, p)
}

func (r *FilesystemDirectoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan FilesystemDirectoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p := plan.Path.ValueString()
	st, err := r.ensure(ctx, p, plan.Mode)
	if err != nil {
		resp.Diagnostics.AddError("Create directory failed", err.Error())
		return
	}
	plan.ID = plan.Path
	plan.Mode = modeFromStat(plan.Mode, st.Mode)
	resp.Diagnostics.Append(listing.SetIdentity(ctx, resp.Identity, p)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read stats the directory; a directory that is gone is removed from state,
// so the next apply makes it again.
func (r *FilesystemDirectoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state FilesystemDirectoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	st, err := r.stat(ctx, state.Path.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read directory failed", err.Error())
		return
	}
	state.Mode = modeFromStat(state.Mode, st.Mode)
	resp.Diagnostics.Append(listing.SetIdentity(ctx, resp.Identity, state.ID.ValueString())...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only changes the mode: path forces a new directory.
func (r *FilesystemDirectoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan FilesystemDirectoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p := plan.Path.ValueString()
	st, err := r.stat(ctx, p)
	if err == nil {
		err = r.setMode(ctx, p, plan.Mode, st)
	}
	if err == nil {
		st, err = r.stat(ctx, p)
	}
	if err != nil {
		resp.Diagnostics.AddError("Update directory failed", err.Error())
		return
	}
	plan.ID = plan.Path
	plan.Mode = modeFromStat(plan.Mode, st.Mode)
	resp.Diagnostics.Append(listing.SetIdentity(ctx, resp.Identity, p)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete only removes the directory from state: TrueNAS has no public
// method that removes a directory.
func (r *FilesystemDirectoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state FilesystemDirectoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.AddWarning("Directory left in place",
		fmt.Sprintf("TrueNAS has no API to remove a directory, so %s was only removed from Terraform state. "+
			"It goes when its dataset is destroyed.", state.Path.ValueString()))
}

// ImportState adopts an existing directory by path.
func (r *FilesystemDirectoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p, diags := listing.ImportString(ctx, req)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	st, err := r.stat(ctx, p)
	if err != nil {
		resp.Diagnostics.AddError("Import directory failed", err.Error())
		return
	}
	state := FilesystemDirectoryModel{
		ID:   types.StringValue(p),
		Path: types.StringValue(p),
		Mode: modeFromStat(normalize.NewOctalModeNull(), st.Mode),
	}
	resp.Diagnostics.Append(listing.SetIdentity(ctx, resp.Identity, p)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
