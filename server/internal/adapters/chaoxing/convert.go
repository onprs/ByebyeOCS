package chaoxing

import (
	"errors"

	pkg "github.com/onprs/ByebyeOCS-Chaoxing"
	"github.com/onprs/ByebyeOCS/server/internal/auth"
	"github.com/onprs/ByebyeOCS/server/internal/learning"
)

func convertError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pkg.ErrInvalidCredentials) {
		return auth.ErrInvalidCredentials
	}
	var failure *pkg.Failure
	if errors.As(err, &failure) && failure != nil {
		return &learning.Failure{
			Code:       failure.Code,
			Class:      learning.FailureClass(failure.Class),
			RetryAfter: failure.RetryAfter,
			Detail:     failure.Detail,
		}
	}
	return err
}

func fromLearningCourseRef(ref learning.PlatformCourseRef) pkg.PlatformCourseRef {
	return pkg.PlatformCourseRef{
		ExternalCourseID: ref.ExternalCourseID,
		ExternalClassID:  ref.ExternalClassID,
		CPI:              ref.CPI,
		CycleKey:         ref.CycleKey,
	}
}

func toLearningCourseRef(ref pkg.PlatformCourseRef) learning.PlatformCourseRef {
	return learning.PlatformCourseRef{
		ExternalCourseID: ref.ExternalCourseID,
		ExternalClassID:  ref.ExternalClassID,
		CPI:              ref.CPI,
		CycleKey:         ref.CycleKey,
	}
}

func fromLearningTaskRef(ref learning.PlatformTaskRef) pkg.PlatformTaskRef {
	return pkg.PlatformTaskRef{
		CardIndex:         ref.CardIndex,
		Course:            fromLearningCourseRef(ref.Course),
		ChapterExternalID: ref.ChapterExternalID,
		ObjectID:          ref.ObjectID,
		TaskPointID:       ref.TaskPointID,
	}
}

func fromLearningStructureHint(hint learning.CourseStructureHint) pkg.CourseStructureHint {
	return pkg.CourseStructureHint{
		ModifiedAt: hint.ModifiedAt,
		Indexes:    hint.Indexes,
	}
}

func toLearningPlatformCapabilities(cap pkg.PlatformCapabilities) learning.PlatformCapabilities {
	return learning.PlatformCapabilities{
		Adapter:             cap.Adapter,
		CourseRead:          cap.CourseRead,
		TaskCheck:           cap.TaskCheck,
		CredentialVerify:    cap.CredentialVerify,
		ReadRequiresSession: cap.ReadRequiresSession,
		DisabledReason:      cap.DisabledReason,
	}
}

func toLearningCourses(courses []pkg.PlatformCourse) []learning.PlatformCourse {
	if courses == nil {
		return nil
	}
	result := make([]learning.PlatformCourse, len(courses))
	for i, item := range courses {
		result[i] = learning.PlatformCourse{
			ExternalCourseID: item.ExternalCourseID,
			ExternalClassID:  item.ExternalClassID,
			CPI:              item.CPI,
			Title:            item.Title,
			Teacher:          item.Teacher,
			Term:             item.Term,
			CoverURL:         item.CoverURL,
			CoverKnown:       item.CoverKnown,
			PlatformState:    item.PlatformState,
		}
	}
	return result
}

func toLearningCourseSnapshot(snapshot pkg.PlatformCourseSnapshot) learning.PlatformCourseSnapshot {
	chapters := make([]learning.PlatformChapter, len(snapshot.Chapters))
	for i, chapter := range snapshot.Chapters {
		attachments := make([]learning.PlatformAttachment, len(chapter.Attachments))
		for j, att := range chapter.Attachments {
			attachments[j] = learning.PlatformAttachment{
				CardIndex:         att.CardIndex,
				ObjectID:          att.ObjectID,
				TaskPointID:       att.TaskPointID,
				Kind:              att.Kind,
				Title:             att.Title,
				DurationSeconds:   att.DurationSeconds,
				PlayedSeconds:     att.PlayedSeconds,
				Passed:            att.Passed,
				PassedKnown:       att.PassedKnown,
				SortOrder:         att.SortOrder,
				ProgressCheckedAt: att.ProgressCheckedAt,
			}
		}
		chapters[i] = learning.PlatformChapter{
			ExternalID:       chapter.ExternalID,
			ParentExternalID: chapter.ParentExternalID,
			Number:           chapter.Number,
			IsGroup:          chapter.IsGroup,
			Closed:           chapter.Closed,
			Title:            chapter.Title,
			SortOrder:        chapter.SortOrder,
			Attachments:      attachments,
		}
	}
	return learning.PlatformCourseSnapshot{
		Course:             toLearningCourseRef(snapshot.Course),
		Title:              snapshot.Title,
		Teacher:            snapshot.Teacher,
		Term:               snapshot.Term,
		Adapter:            snapshot.Adapter,
		Chapters:           chapters,
		SkippedAttachments: snapshot.SkippedAttachments,
		PlatformModifiedAt: snapshot.PlatformModifiedAt,
	}
}

func toLearningPlatformCheck(check pkg.PlatformCheck) learning.PlatformCheck {
	return learning.PlatformCheck{
		Status:          check.Status,
		Passed:          check.Passed,
		CheckedAt:       check.CheckedAt,
		Source:          check.Source,
		PlayTimeSeconds: check.PlayTimeSeconds,
		Note:            check.Note,
	}
}

func toLearningExecutorCapabilities(cap pkg.ExecutorCapabilities) learning.ExecutorCapabilities {
	return learning.ExecutorCapabilities{
		Name:                  cap.Name,
		Enabled:               cap.Enabled,
		TaskKinds:             cap.TaskKinds,
		ProducesMediaEvidence: cap.ProducesMediaEvidence,
		SafeLeaseRecovery:     cap.SafeLeaseRecovery,
		DisabledReason:        cap.DisabledReason,
	}
}

func toLearningObservation(obs pkg.Observation) learning.Observation {
	return learning.Observation{
		Fraction:        obs.Fraction,
		PositionSeconds: obs.PositionSeconds,
		DurationSeconds: obs.DurationSeconds,
		Source:          obs.Source,
		ObservedAt:      obs.ObservedAt,
		Note:            obs.Note,
	}
}

func toLearningExecutionResult(result pkg.ExecutionResult) learning.ExecutionResult {
	out := learning.ExecutionResult{
		Completed:        result.Completed,
		StopAcknowledged: result.StopAcknowledged,
		Observation:      toLearningObservation(result.Observation),
		Media: learning.MediaEvidence{
			Available:  result.Media.Available,
			Source:     result.Media.Source,
			Detail:     result.Media.Detail,
			ObservedAt: result.Media.ObservedAt,
		},
	}
	if result.PlatformCompletion != nil {
		check := toLearningPlatformCheck(*result.PlatformCompletion)
		out.PlatformCompletion = &check
	}
	return out
}

func toLearningWorkSheet(sheet pkg.WorkSheet) learning.WorkSheet {
	questions := make([]learning.WorkQuestion, len(sheet.Questions))
	for i, q := range sheet.Questions {
		options := make([]learning.WorkOption, len(q.Options))
		for j, opt := range q.Options {
			options[j] = learning.WorkOption{
				Label: opt.Label,
				Value: opt.Value,
				Text:  opt.Text,
			}
		}
		images := make([]learning.WorkImage, len(q.Images))
		for j, img := range q.Images {
			images[j] = learning.WorkImage{
				ID:       img.ID,
				MIMEType: img.MIMEType,
				Base64:   img.Base64,
			}
		}
		audios := make([]learning.WorkAudio, len(q.Audios))
		for j, aud := range q.Audios {
			audios[j] = learning.WorkAudio{
				ID:       aud.ID,
				MIMEType: aud.MIMEType,
				Base64:   aud.Base64,
			}
		}
		questions[i] = learning.WorkQuestion{
			ID:      q.ID,
			Type:    q.Type,
			Title:   q.Title,
			Options: options,
			Blanks:  q.Blanks,
			Images:  images,
			Audios:  audios,
		}
	}
	return learning.WorkSheet{
		Fingerprint: sheet.Fingerprint,
		Questions:   questions,
		Submitted:   sheet.Submitted,
	}
}

func fromLearningWorkAnswers(answers []learning.WorkAnswer) []pkg.WorkAnswer {
	if answers == nil {
		return nil
	}
	result := make([]pkg.WorkAnswer, len(answers))
	for i, item := range answers {
		result[i] = pkg.WorkAnswer{
			QuestionID: item.QuestionID,
			Values:     item.Values,
		}
	}
	return result
}
