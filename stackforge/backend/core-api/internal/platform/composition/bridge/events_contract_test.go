package bridge_test

import (
	"encoding/json"
	"testing"
	"time"

	activityconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity/adapters/in/consumer"
	duelsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/adapters/in/consumer"
	duelsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/domain"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	invitesconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites/adapters/in/consumer"
	leaderboardconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard/adapters/in/consumer"
	notificationsconsumer "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications/adapters/in/consumer"
	ordersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders/domain"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
)

// roundTrip маршалит событие издателя так же, как outbox, и декодирует его
// локальной структурой консьюмера — ловит расхождение контракта по именам
// полей и имени события.
func roundTrip(t *testing.T, pub any, local any) {
	t.Helper()
	raw, err := json.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, local); err != nil {
		t.Fatal(err)
	}
}

// Событие «время напоминания наступило»: издатель groups (через планировщик) и
// подписчик notifications связаны только именем события и JSON-полями.
func TestReminderDueContract(t *testing.T) {
	pub := groupsdomain.ReminderDue{GroupID: 1, LessonID: 3, Kind: groupsdomain.ReminderDueSoon, At: time.Now()}
	if pub.Name() != notificationsconsumer.ReminderDueEvent {
		t.Fatalf("имя события: %q != %q", pub.Name(), notificationsconsumer.ReminderDueEvent)
	}
	var got notificationsconsumer.ReminderDue
	roundTrip(t, pub, &got)
	if got.GroupID != 1 || got.LessonID != 3 || got.Kind != "soon" || !got.At.Equal(pub.At) {
		t.Fatalf("поля не совпали: %+v", got)
	}
	if string(groupsdomain.ReminderOpened) != "opened" || string(groupsdomain.ReminderDueSoon) != "soon" {
		t.Fatal("виды «opened»/«soon» — часть контракта с подписчиком")
	}
}

func TestEventContracts(t *testing.T) {
	courseID := int64(7)

	t.Run("ProgressUpdated -> leaderboard", func(t *testing.T) {
		pub := enrollmentdomain.ProgressUpdated{EnrollmentID: 1, UserID: 2, CourseID: 3, Progress: 50, UpdatedAt: time.Now()}
		if pub.Name() != leaderboardconsumer.ProgressUpdatedEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), leaderboardconsumer.ProgressUpdatedEvent)
		}
		var got leaderboardconsumer.ProgressUpdated
		roundTrip(t, pub, &got)
		if got.UserID != 2 || got.CourseID != 3 || got.Progress != 50 || !got.UpdatedAt.Equal(pub.UpdatedAt) {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})

	t.Run("UserDeleted -> leaderboard", func(t *testing.T) {
		pub := usersdomain.UserDeleted{UserID: 9}
		if pub.Name() != leaderboardconsumer.UserDeletedEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), leaderboardconsumer.UserDeletedEvent)
		}
		var got leaderboardconsumer.UserDeleted
		roundTrip(t, pub, &got)
		if got.UserID != 9 {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})

	t.Run("Graded -> duels", func(t *testing.T) {
		pub := submissionsdomain.Graded{SubmissionID: 1, TaskID: 2, CourseID: &courseID, UserID: 3, Passed: true, DryRun: true}
		if pub.Name() != duelsconsumer.GradedEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), duelsconsumer.GradedEvent)
		}
		var got duelsconsumer.Graded
		roundTrip(t, pub, &got)
		if got.TaskID != 2 || got.UserID != 3 || !got.Passed || !got.DryRun {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})

	t.Run("UserRegistered -> invites", func(t *testing.T) {
		pub := usersdomain.UserRegistered{UserID: 5, Email: "a@b.c"}
		if pub.Name() != invitesconsumer.UserRegisteredEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), invitesconsumer.UserRegisteredEvent)
		}
		var got invitesconsumer.UserRegistered
		roundTrip(t, pub, &got)
		if got.UserID != 5 || got.Email != "a@b.c" {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})

	t.Run("StudentEnrolled/Graded/Challenged/Accepted -> notifications", func(t *testing.T) {
		enrolled := enrollmentdomain.StudentEnrolled{EnrollmentID: 1, UserID: 2, CourseID: 3, EnrolledAt: time.Now()}
		if enrolled.Name() != notificationsconsumer.StudentEnrolledEvent {
			t.Fatalf("имя StudentEnrolled: %q", enrolled.Name())
		}
		var e notificationsconsumer.StudentEnrolled
		roundTrip(t, enrolled, &e)
		if e.UserID != 2 || e.CourseID != 3 {
			t.Fatalf("StudentEnrolled: %+v", e)
		}

		comment := "не хватает прав на /var/log"
		graded := submissionsdomain.Graded{SubmissionID: 1, TaskID: 2, CourseID: &courseID, UserID: 3, Passed: false, Comment: &comment, DryRun: true, Manual: true}
		if graded.Name() != notificationsconsumer.GradedEvent {
			t.Fatalf("имя Graded: %q", graded.Name())
		}
		var g notificationsconsumer.Graded
		roundTrip(t, graded, &g)
		if g.TaskID != 2 || g.UserID != 3 || g.Passed || g.CourseID == nil || *g.CourseID != 7 || !g.DryRun || !g.Manual {
			t.Fatalf("Graded: %+v", g)
		}
		if g.Comment == nil || *g.Comment != comment {
			t.Fatalf("Graded.Comment = %v, ожидали %q", g.Comment, comment)
		}

		ch := duelsdomain.Challenged{DuelID: 1, ChallengerID: 2, OpponentID: 3, TaskID: 4}
		if ch.Name() != notificationsconsumer.ChallengedEvent {
			t.Fatalf("имя Challenged: %q", ch.Name())
		}
		var c notificationsconsumer.Challenged
		roundTrip(t, ch, &c)
		if c.ChallengerID != 2 || c.OpponentID != 3 || c.TaskID != 4 {
			t.Fatalf("Challenged: %+v", c)
		}

		accepted := duelsdomain.Accepted{DuelID: 5, ChallengerID: 2, OpponentID: 3, TaskID: 4, StartedAt: time.Now()}
		if accepted.Name() != notificationsconsumer.AcceptedEvent {
			t.Fatalf("имя Accepted: %q", accepted.Name())
		}
		var a notificationsconsumer.Accepted
		roundTrip(t, accepted, &a)
		if a.DuelID != 5 || a.ChallengerID != 2 || a.OpponentID != 3 || a.TaskID != 4 {
			t.Fatalf("Accepted: %+v", a)
		}
	})

	t.Run("Graded -> activity", func(t *testing.T) {
		pub := submissionsdomain.Graded{SubmissionID: 1, TaskID: 2, CourseID: &courseID, UserID: 3, Passed: true, DryRun: true}
		if pub.Name() != activityconsumer.GradedEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), activityconsumer.GradedEvent)
		}
		var got activityconsumer.Graded
		roundTrip(t, pub, &got)
		if got.SubmissionID != 1 || got.TaskID != 2 || got.UserID != 3 || !got.Passed || !got.DryRun {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})

	t.Run("Finished -> activity", func(t *testing.T) {
		winnerID := int64(2)
		delta := 14
		pub := duelsdomain.Finished{DuelID: 1, ChallengerID: 2, OpponentID: 3, WinnerID: &winnerID, Mode: duelsdomain.ModeRanked, EloDelta: &delta}
		if pub.Name() != activityconsumer.DuelFinishedEvent {
			t.Fatalf("имя события: %q != %q", pub.Name(), activityconsumer.DuelFinishedEvent)
		}
		var got activityconsumer.DuelFinished
		roundTrip(t, pub, &got)
		if got.DuelID != 1 || got.ChallengerID != 2 || got.OpponentID != 3 || got.WinnerID == nil || *got.WinnerID != 2 {
			t.Fatalf("поля не совпали: %+v", got)
		}
		if got.Mode != "ranked" || got.EloDelta == nil || *got.EloDelta != 14 {
			t.Fatalf("поля не совпали: %+v", got)
		}
	})
}

// Событие «заказ оплачен»: издатель orders, подписчик notifications (письмо-квитанция).
func TestOrderPaidContract(t *testing.T) {
	pub := ordersdomain.OrderPaid{OrderID: 5, UserID: 7, CourseID: 9, AmountRub: 1500}
	if pub.Name() != notificationsconsumer.OrderPaidEvent {
		t.Fatalf("имя события: %q != %q", pub.Name(), notificationsconsumer.OrderPaidEvent)
	}
	var got notificationsconsumer.OrderPaid
	roundTrip(t, pub, &got)
	if got.OrderID != 5 || got.UserID != 7 || got.CourseID != 9 || got.AmountRub != 1500 {
		t.Fatalf("поля не совпали: %+v", got)
	}
}
