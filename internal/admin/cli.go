package admin

import (
	"context"
	"strconv"

	"github.com/spf13/cobra"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/render"
)

// ListLimitsFn lists a plan's limits and every override as the system actor; the caller boots the server graph.
type ListLimitsFn func(ctx context.Context, plan string) (LimitList, error)

// SetLimitFn sets a limit for a plan or one subject and returns the value that now applies; the caller boots the server graph.
type SetLimitFn func(ctx context.Context, t Target, key string, value int64) (limits.Def, int64, error)

// UnsetLimitFn removes a plan's or one subject's limit and returns the value that now applies; the caller boots the server graph.
type UnsetLimitFn func(ctx context.Context, t Target, key string) (limits.Def, int64, error)

// NewCmd builds the admin command around its subcommands.
func NewCmd(subs ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "admin",
		Short:   "Administer the platform (operator, needs database access)",
		GroupID: "tenancy",
	}
	cmd.AddCommand(subs...)
	return cmd
}

// NewLimitsCmd builds admin limits list, set and unset.
func NewLimitsCmd(list ListLimitsFn, set SetLimitFn, unset UnsetLimitFn) *cobra.Command {
	cmd := &cobra.Command{Use: "limits", Short: "List and change plan limits and overrides"}
	cmd.AddCommand(newListCmd(list), newSetCmd(set), newUnsetCmd(unset))
	return cmd
}

func newListCmd(list ListLimitsFn) *cobra.Command {
	var plan string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List a plan's limits and every override",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := list(cmd.Context(), plan)
			if err != nil {
				return err
			}
			if isJSON(cmd) {
				return render.JSON(cmd.OutOrStdout(), listMap(l))
			}
			rows := make([][]string, 0, len(l.Limits))
			for _, r := range l.Limits {
				stored := "-"
				if r.Plan != nil {
					stored = value(*r.Plan)
				}
				rows = append(rows, []string{r.Key, r.Subject, value(r.Default), stored, value(r.Effective)})
			}
			if err := render.Table(cmd.OutOrStdout(), []string{"KEY", "SUBJECT", "DEFAULT", "PLAN", "EFFECTIVE"}, rows); err != nil {
				return err
			}
			if len(l.Overrides) == 0 {
				return nil
			}
			cmd.Println()
			rows = make([][]string, 0, len(l.Overrides))
			for _, o := range l.Overrides {
				rows = append(rows, []string{o.SubjectKind, o.SubjectID, o.Key, value(o.Value)})
			}
			return render.Table(cmd.OutOrStdout(), []string{"SUBJECT_KIND", "SUBJECT_ID", "KEY", "VALUE"}, rows)
		},
	}
	cmd.Flags().StringVar(&plan, "plan", limits.DefaultPlan, "Plan to list")
	return cmd
}

func newSetCmd(set SetLimitFn) *cobra.Command {
	var t Target
	cmd := &cobra.Command{
		Use:   "set <key> <value|unlimited>",
		Short: "Set a limit for a plan or one organization, user or project",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := parseValue(args[1])
			if err != nil {
				return err
			}
			def, effective, err := set(cmd.Context(), t, args[0], v)
			if err != nil {
				return err
			}
			return printEffective(cmd, def, t, effective)
		},
	}
	targetFlags(cmd, &t)
	return cmd
}

func newUnsetCmd(unset UnsetLimitFn) *cobra.Command {
	var t Target
	cmd := &cobra.Command{
		Use:   "unset <key>",
		Short: "Remove a plan's or one subject's limit, so the next level applies",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			def, effective, err := unset(cmd.Context(), t, args[0])
			if err != nil {
				return err
			}
			return printEffective(cmd, def, t, effective)
		},
	}
	targetFlags(cmd, &t)
	return cmd
}

func targetFlags(cmd *cobra.Command, t *Target) {
	cmd.Flags().StringVar(&t.Plan, "plan", "", "Plan name")
	cmd.Flags().StringVar(&t.OrgID, "org-id", "", "Organization public id")
	cmd.Flags().StringVar(&t.UserID, "user-id", "", "User public id")
	cmd.Flags().StringVar(&t.ProjectID, "project-id", "", "Project public id")
	cmd.MarkFlagsMutuallyExclusive("plan", "org-id", "user-id", "project-id")
	cmd.MarkFlagsOneRequired("plan", "org-id", "user-id", "project-id")
}

func parseValue(s string) (int64, error) {
	if s == "unlimited" {
		return limits.Unlimited, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, apperror.Invalid("value", apperror.FieldInvalid)
	}
	return v, nil
}

func value(v int64) string {
	if v == limits.Unlimited {
		return "unlimited"
	}
	return strconv.FormatInt(v, 10)
}

func target(t Target) (kind, id string) {
	switch {
	case t.Plan != "":
		return "plan", t.Plan
	case t.OrgID != "":
		return "org", t.OrgID
	case t.UserID != "":
		return "user", t.UserID
	default:
		return "project", t.ProjectID
	}
}

func printEffective(cmd *cobra.Command, def limits.Def, t Target, effective int64) error {
	kind, id := target(t)
	if isJSON(cmd) {
		return render.JSON(cmd.OutOrStdout(), map[string]any{"key": string(def.Key), "target": kind, "targetId": id, "effective": effective})
	}
	cmd.Printf("%s for %s %s is now %s\n", def.Key, kind, id, value(effective))
	return nil
}

func listMap(l LimitList) map[string]any {
	rows := make([]map[string]any, 0, len(l.Limits))
	for _, r := range l.Limits {
		rows = append(rows, map[string]any{
			"key": r.Key, "subject": r.Subject, "default": r.Default, "plan": r.Plan, "effective": r.Effective,
		})
	}
	overrides := make([]map[string]any, 0, len(l.Overrides))
	for _, o := range l.Overrides {
		overrides = append(overrides, map[string]any{
			"subjectKind": o.SubjectKind, "subjectId": o.SubjectID, "key": o.Key, "value": o.Value,
		})
	}
	return map[string]any{"plan": l.Plan, "limits": rows, "overrides": overrides}
}

func isJSON(cmd *cobra.Command) bool {
	switch render.Detect(cmd) {
	case render.FormatJSON, render.FormatNDJSON:
		return true
	default:
		return false
	}
}
