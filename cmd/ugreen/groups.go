package main

// Groups CLI commands (issue #14): list, get, create, update, and delete
// local user groups. list and get are read-only, so --dry-run is rejected;
// the rest are mutating and preview their request. update follows
// read-modify-write: it reads the current group and overlays only the flags
// passed. The member list references users by name; --member (and
// --set-member) replace it, while --add-member / --rm-member edit it
// incrementally (issue #10).

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/groups"
	"github.com/spf13/cobra"
)

// newGroupCmd builds the group domain.
func newGroupCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "group",
		Short: "User groups: list, get, create, update, and delete local groups",
	}
	cmd.AddCommand(
		newGroupListCmd(a),
		newGroupGetCmd(a),
		newGroupCreateCmd(a),
		newGroupUpdateCmd(a),
		newGroupDeleteCmd(a),
	)
	return cmd
}

// groupListResult is the output of "ugreen group list". It embeds the SDK's
// Group so the -o json form is the wire shape.
type groupListResult struct {
	Groups []groups.Group `json:"groups"`
}

func (r groupListResult) String() string {
	if len(r.Groups) == 0 {
		return "no groups"
	}
	var b strings.Builder
	for _, g := range r.Groups {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\n", g.GID, g.Name, memberList(g.MemberNames()), g.Description)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newGroupListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List local user groups",
		Long: `Lists the administrator-created local user groups (GET
/v1/group/list): gid, name, members, and description. The built-in
admin, users, and ughomeusers groups are not listed.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'group list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := groups.List(cmd.Context(), c)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].GID < list[j].GID })
			return a.printResult(groupListResult{Groups: list})
		},
	}
}

// groupGetResult is the output of "ugreen group get". It embeds the SDK's
// Group so the -o json form is the wire shape.
type groupGetResult struct {
	groups.Group
}

func (r groupGetResult) String() string {
	return fmt.Sprintf("%s (gid %d): members: %s; %s",
		r.Name, r.GID, memberList(r.MemberNames()), r.Description)
}

func newGroupGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <gid>",
		Short: "Show one local user group",
		Long:  `Shows one local user group (GET /v1/group/info/{gid}).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'group get' sends no request")
			}
			gid, err := parseGID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			g, err := groups.Get(cmd.Context(), c, gid)
			if err != nil {
				return err
			}
			return a.printResult(groupGetResult{Group: *g})
		},
	}
}

// groupCreateFlags are the flags of "group create".
type groupCreateFlags struct {
	name        string
	description string
	members     []string
}

func (f *groupCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "group name (required)")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringArrayVar(&f.members, "member", nil, "member username (repeatable)")
}

func (f *groupCreateFlags) request() groups.CreateRequest {
	return groups.CreateRequest{
		Name: f.name, Description: f.description, Members: f.members,
	}
}

// groupCreateResult is the output of "ugreen group create".
type groupCreateResult struct {
	GID  int    `json:"gid"`
	Name string `json:"name"`
}

func (r groupCreateResult) String() string {
	return fmt.Sprintf("created group %s (gid %d)", r.Name, r.GID)
}

func newGroupCreateCmd(a *app) *cobra.Command {
	f := &groupCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a local user group",
		Long: `Creates a local user group (POST /v1/group/create). Members are
existing local users, named with --member. With --dry-run the request is
previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := f.request()
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/group/create", groupPreviewBody(req))
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			gid, err := groups.Create(cmd.Context(), c, req)
			if err != nil {
				return err
			}
			return a.printResult(groupCreateResult{GID: gid, Name: req.Name})
		},
	}
	f.add(cmd)
	return cmd
}

// groupUpdateFlags are the flags of "group update".
type groupUpdateFlags struct {
	name        string
	description string
	members     []string

	memberEdits listFlags
}

func (f *groupUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "group name")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringArrayVar(&f.members, "member", nil, "replace the member list (repeatable)")
	f.memberEdits.register(cmd, "member", "member")
}

// overlay applies only the flags the user passed to req, preserving the
// current values of the rest.
func (f *groupUpdateFlags) overlay(cmd *cobra.Command, req *groups.UpdateRequest) error {
	overlayString(cmd, "name", &req.Name, f.name)
	overlayString(cmd, "description", &req.Description, f.description)
	if cmd.Flags().Changed("member") || f.memberEdits.changed(cmd, "member") {
		members, err := f.memberEdits.applyStrings(cmd, "member", "member", req.Members, f.members)
		if err != nil {
			return err
		}
		req.Members = members
	}
	return nil
}

func newGroupUpdateCmd(a *app) *cobra.Command {
	f := &groupUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <gid>",
		Short: "Update a local user group",
		Long: `Updates a local user group (POST /v1/group/edit). The API takes
the whole member list, so the command reads the current group and overlays
only the flags you pass (read-modify-write). The member list is edited
incrementally with --add-member / --rm-member (or replaced with --member /
--set-member). With --dry-run the request is previewed without sending it
(the current group is still read, so credentials and network are needed).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			gid, err := parseGID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := groups.Get(cmd.Context(), c, gid)
			if err != nil {
				return err
			}
			req := groups.UpdateRequestFromGroup(*current)
			if err := f.overlay(cmd, &req); err != nil {
				return err
			}
			if err := req.Validate(gid); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/group/edit", groupPreviewBodyForUpdate(gid, req))
			}
			if err := groups.Update(cmd.Context(), c, gid, req); err != nil {
				return err
			}
			return a.printResult(groupUpdateResult{GID: gid})
		},
	}
	f.add(cmd)
	return cmd
}

// groupUpdateResult is the output of "ugreen group update".
type groupUpdateResult struct {
	GID int `json:"gid"`
}

func (r groupUpdateResult) String() string {
	return fmt.Sprintf("updated group %d", r.GID)
}

// groupDeleteResult is the output of "ugreen group delete".
type groupDeleteResult struct {
	GID int `json:"gid"`
}

func (r groupDeleteResult) String() string {
	return fmt.Sprintf("deleted group %d", r.GID)
}

func newGroupDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <gid>",
		Short: "Delete a local user group",
		Long: `Deletes a local user group (DELETE /v1/group/delete). The body is
the gid array the web UI sends. With --dry-run the request is previewed
without sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			gid, err := parseGID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, "/v1/group/delete", []int{gid})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := groups.Delete(cmd.Context(), c, gid); err != nil {
				return err
			}
			return a.printResult(groupDeleteResult{GID: gid})
		},
	}
}

// parseGID parses a numeric group id.
func parseGID(s string) (int, error) {
	gid, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || gid <= 0 {
		return 0, fmt.Errorf("invalid gid %q (want a positive integer)", s)
	}
	return gid, nil
}

// memberList renders member names for text output, or "-" when empty.
func memberList(names []string) string {
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, ",")
}

// groupPreviewBody is the previewed wire body of a group create.
func groupPreviewBody(req groups.CreateRequest) map[string]any {
	return map[string]any{
		"groupname": req.Name, "description": req.Description,
		"users": previewGroups(req.Members),
	}
}

// groupPreviewBodyForUpdate is the previewed wire body of a group update.
func groupPreviewBodyForUpdate(gid int, req groups.UpdateRequest) map[string]any {
	return map[string]any{
		"gid": gid, "groupname": req.Name, "description": req.Description,
		"users": previewGroups(req.Members),
	}
}
