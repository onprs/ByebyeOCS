package learning

import (
	"errors"

	chaoxing "github.com/onprs/ByebyeOCS-Chaoxing"
)

// MapWorkAnswer 委托独立 chaoxing 包执行确定性选项/答案映射，
// 只接受无歧义的选项标签、完整选项文本或对应题型的标准答案。
func MapWorkAnswer(question WorkQuestion, raw string) (WorkAnswer, error) {
	options := make([]chaoxing.WorkOption, len(question.Options))
	for i, opt := range question.Options {
		options[i] = chaoxing.WorkOption{
			Label: opt.Label,
			Value: opt.Value,
			Text:  opt.Text,
		}
	}
	mapped, err := chaoxing.MapWorkAnswer(chaoxing.WorkQuestion{
		ID:      question.ID,
		Type:    question.Type,
		Title:   question.Title,
		Options: options,
		Blanks:  question.Blanks,
	}, raw)
	if err != nil {
		var failure *chaoxing.Failure
		if errors.As(err, &failure) && failure != nil {
			return WorkAnswer{}, &Failure{
				Code:       failure.Code,
				Class:      FailureClass(failure.Class),
				RetryAfter: failure.RetryAfter,
				Detail:     failure.Detail,
			}
		}
		return WorkAnswer{}, err
	}
	return WorkAnswer{QuestionID: mapped.QuestionID, Values: mapped.Values}, nil
}
