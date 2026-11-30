package source

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sort"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"

	"github.com/tvooo/timnl/internal/config"
)

type Task struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Due   *time.Time `json:"due,omitempty"`
	Notes string     `json:"notes,omitempty"`
}

type Tasks struct {
	// Open tasks, by due date; tasks without one last.
	Tasks []Task `json:"tasks"`
}

func FetchTasks(c *config.Tasks, loc *time.Location) func(context.Context) (Tasks, error) {
	return func(ctx context.Context) (Tasks, error) {
		client, all, err := calendars(ctx, c.DAV)
		if err != nil {
			return Tasks{}, err
		}
		lists := slices.DeleteFunc(all, func(c caldav.Calendar) bool {
			return !slices.Contains(c.SupportedComponentSet, "VTODO")
		})
		if len(lists) == 0 {
			return Tasks{}, fmt.Errorf("no task lists among %d calendars", len(all))
		}
		list := lists[0]
		if c.List != "" {
			i := slices.IndexFunc(lists, func(l caldav.Calendar) bool { return l.Name == c.List })
			if i < 0 {
				var names []string
				for _, l := range lists {
					names = append(names, l.Name)
				}
				return Tasks{}, fmt.Errorf("task list %q not found, have %q", c.List, names)
			}
			list = lists[i]
		}

		objects, err := client.QueryCalendar(ctx, list.Path, &caldav.CalendarQuery{
			CompFilter: caldav.CompFilter{Name: "VCALENDAR", Comps: []caldav.CompFilter{{Name: "VTODO"}}},
		})
		if err != nil {
			return Tasks{}, fmt.Errorf("%s: %w", list.Name, err)
		}

		var tasks Tasks
		for _, obj := range objects {
			for _, todo := range obj.Data.Children {
				if todo.Name != ical.CompToDo {
					continue
				}
				if status, _ := todo.Props.Text(ical.PropStatus); status == "COMPLETED" {
					continue
				}
				title, _ := todo.Props.Text(ical.PropSummary)
				if title == "" {
					continue
				}
				task := Task{Title: title}
				task.ID, _ = todo.Props.Text(ical.PropUID)
				task.Notes, _ = todo.Props.Text(ical.PropDescription)
				if todo.Props.Get(ical.PropDue) != nil {
					due, _, err := dateTime(todo.Props, ical.PropDue, loc)
					if err != nil {
						log.Printf("[tasks] %q: %v", title, err)
					} else {
						task.Due = &due
					}
				}
				tasks.Tasks = append(tasks.Tasks, task)
			}
		}
		sort.SliceStable(tasks.Tasks, func(i, j int) bool {
			a, b := tasks.Tasks[i].Due, tasks.Tasks[j].Due
			return a != nil && (b == nil || a.Before(*b))
		})
		return tasks, nil
	}
}
