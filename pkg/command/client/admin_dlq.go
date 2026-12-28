package command

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"text/template"

	v1 "github.com/gexec/gexec/pkg/api/v1"
	"github.com/spf13/cobra"
)

type adminDlqListBind struct {
	Format string
	Order  string
}

// tmplAdminDlqList represents a row within the dead letter listing.
var tmplAdminDlqList = "{{ range . }}Sequence: \x1b[33m{{ .Sequence }} \x1b[0m" + `
Queue: {{ .Queue }}
Error: {{ .Error }}
Attempts: {{ .Attempts }}
Failed at: {{ .FailedAt }}
Size: {{ .Size }}
{{ with .TraceID -}}
Trace: {{ . }}
{{ end -}}

{{ end -}}`

var (
	adminDlqCmd = &cobra.Command{
		Use:   "dlq",
		Short: "Dead letter queue of the background jobs",
		Args:  cobra.NoArgs,
	}

	adminDlqListCmd = &cobra.Command{
		Use:   "list",
		Short: "List the jobs in the dead letter queue",
		Run: func(ccmd *cobra.Command, args []string) {
			Handle(ccmd, args, adminDlqListAction)
		},
		Args: cobra.NoArgs,
	}

	adminDlqRetryCmd = &cobra.Command{
		Use:   "retry <sequence>",
		Short: "Put a dead letter back on its queue as a new job",
		Run: func(ccmd *cobra.Command, args []string) {
			Handle(ccmd, args, adminDlqRetryAction)
		},
		Args: cobra.ExactArgs(1),
	}

	adminDlqDiscardCmd = &cobra.Command{
		Use:   "discard <sequence>",
		Short: "Discard a dead letter for good",
		Run: func(ccmd *cobra.Command, args []string) {
			Handle(ccmd, args, adminDlqDiscardAction)
		},
		Args: cobra.ExactArgs(1),
	}

	adminDlqListArgs = adminDlqListBind{}
)

func init() {
	adminCmd.AddCommand(adminDlqCmd)

	adminDlqCmd.AddCommand(adminDlqListCmd)
	adminDlqCmd.AddCommand(adminDlqRetryCmd)
	adminDlqCmd.AddCommand(adminDlqDiscardCmd)

	adminDlqListCmd.Flags().StringVar(
		&adminDlqListArgs.Format,
		"format",
		tmplAdminDlqList,
		"Custom output format",
	)

	adminDlqListCmd.Flags().StringVar(
		&adminDlqListArgs.Order,
		"order",
		"desc",
		"Order by the time of the failure, asc or desc",
	)
}

func adminDlqListAction(ccmd *cobra.Command, _ []string, client *Client) error {
	return adminDlqList(ccmd, client, os.Stdout, adminDlqListArgs)
}

// adminDlqPage is how many dead letters one request of the listing asks for.
const adminDlqPage = 100

func adminDlqList(ccmd *cobra.Command, client *Client, out io.Writer, args adminDlqListBind) error {
	order := v1.ListDeadLettersParamsOrder(args.Order)

	if !order.Valid() {
		return fmt.Errorf("order must be asc or desc")
	}

	tmpl, err := template.New(
		"_",
	).Funcs(
		globalFuncMap,
	).Funcs(
		basicFuncMap,
	).Parse(
		fmt.Sprintln(args.Format),
	)

	if err != nil {
		return fmt.Errorf("failed to process template: %w", err)
	}

	records := []v1.DeadLetter{}

	for {
		resp, err := client.ListDeadLettersWithResponse(
			ccmd.Context(),
			&v1.ListDeadLettersParams{
				Order:  &order,
				Limit:  v1.ToPtr(adminDlqPage),
				Offset: v1.ToPtr(len(records)),
			},
		)

		if err != nil {
			return err
		}

		switch resp.StatusCode() {
		case http.StatusOK:
			if resp.JSON200 == nil {
				return ErrUnknownServerResponse
			}
		case http.StatusForbidden:
			if resp.JSON403 != nil {
				return errors.New(v1.FromPtr(resp.JSON403.Message))
			}

			return errors.New(http.StatusText(http.StatusForbidden))
		case http.StatusInternalServerError:
			if resp.JSON500 != nil {
				return errors.New(v1.FromPtr(resp.JSON500.Message))
			}

			return errors.New(http.StatusText(http.StatusInternalServerError))
		case http.StatusUnauthorized:
			return ErrMissingRequiredCredentials
		default:
			return ErrUnknownServerResponse
		}

		page := resp.JSON200.DeadLetters
		records = append(records, page...)

		if len(page) < adminDlqPage || int64(len(records)) >= resp.JSON200.Total {
			break
		}
	}

	if len(records) == 0 {
		fmt.Fprintln(os.Stderr, "Empty result")

		return nil
	}

	if err := tmpl.Execute(out, records); err != nil {
		return fmt.Errorf("failed to render template: %w", err)
	}

	return nil
}

func parseSequence(value string) (int64, error) {
	sequence, err := strconv.ParseInt(value, 10, 64)

	if err != nil || sequence < 1 {
		return 0, fmt.Errorf("the sequence must be a positive number")
	}

	return sequence, nil
}

func adminDlqRetryAction(ccmd *cobra.Command, args []string, client *Client) error {
	sequence, err := parseSequence(args[0])

	if err != nil {
		return err
	}

	resp, err := client.RetryDeadLetterWithResponse(ccmd.Context(), sequence)

	if err != nil {
		return err
	}

	return adminDlqResult(resp.StatusCode(), resp.JSON403, resp.JSON404, resp.JSON500, "Successfully queued again")
}

func adminDlqDiscardAction(ccmd *cobra.Command, args []string, client *Client) error {
	sequence, err := parseSequence(args[0])

	if err != nil {
		return err
	}

	resp, err := client.DiscardDeadLetterWithResponse(ccmd.Context(), sequence)

	if err != nil {
		return err
	}

	return adminDlqResult(resp.StatusCode(), resp.JSON403, resp.JSON404, resp.JSON500, "Successfully discarded")
}

func adminDlqResult(status int, forbidden, missing, failed *v1.Notification, success string) error {
	switch status {
	case http.StatusOK:
		fmt.Fprintln(os.Stderr, success)
	case http.StatusForbidden:
		return notificationError(forbidden, status)
	case http.StatusNotFound:
		return notificationError(missing, status)
	case http.StatusInternalServerError:
		return notificationError(failed, status)
	case http.StatusUnauthorized:
		return ErrMissingRequiredCredentials
	default:
		return ErrUnknownServerResponse
	}

	return nil
}

func notificationError(notification *v1.Notification, status int) error {
	if notification != nil && notification.Message != nil {
		return errors.New(v1.FromPtr(notification.Message))
	}

	return errors.New(http.StatusText(status))
}
