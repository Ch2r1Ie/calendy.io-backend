package awsses

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type Message struct {
	To          string
	Subject     string
	Text        string
	HTML        string
	Attachments []Attachment
}

type Attachment struct {
	Filename    string
	ContentType string
	Content     []byte
}

func toSendAttachments(in []Attachment) []types.Attachment {
	if len(in) == 0 {
		return nil
	}

	out := make([]types.Attachment, 0, len(in))

	for _, a := range in {
		out = append(out, types.Attachment{
			FileName:           aws.String(a.Filename),
			RawContent:         a.Content,
			ContentType:        aws.String(a.ContentType),
			ContentDisposition: types.AttachmentContentDispositionAttachment,
		})
	}

	return out
}
