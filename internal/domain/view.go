package domain

// ViewType defines the layout a saved database view renders.
type ViewType string

const (
	ViewTypeTable    ViewType = "table"
	ViewTypeKanban   ViewType = "kanban"
	ViewTypeCalendar ViewType = "calendar"
	ViewTypeGallery  ViewType = "gallery"
)

// FilterOperator defines how a view filter compares a column value.
type FilterOperator string

const (
	FilterEquals      FilterOperator = "equals"
	FilterContains    FilterOperator = "contains"
	FilterIsEmpty     FilterOperator = "is_empty"
	FilterIsNotEmpty  FilterOperator = "is_not_empty"
	FilterGreaterThan FilterOperator = "gt"
	FilterLessThan    FilterOperator = "lt"
)

// DefaultTableViewID is the stable identifier of the table view a database
// without saved views reports. It is never written unless the user saves a
// view for the first time.
const DefaultTableViewID = "default-view"

// ViewSort orders rows by a column.
type ViewSort struct {
	ColumnID string `json:"columnId"`
	Desc     bool   `json:"desc"`
}

// ViewFilter keeps rows whose column value matches Value. Value carries the
// option ID for select columns and the scalar text form otherwise.
type ViewFilter struct {
	ColumnID string         `json:"columnId"`
	Operator FilterOperator `json:"operator"`
	Value    string         `json:"value"`
}

// DatabaseView is a named, saved table configuration. It lives inside
// DatabaseDoc, so views travel with the database file.
type DatabaseView struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Type            ViewType     `json:"type"`
	Filters         []ViewFilter `json:"filters"`
	Sorts           []ViewSort   `json:"sorts"`
	GroupByColumnID string       `json:"groupByColumnId,omitempty"`
	DateColumnID    string       `json:"dateColumnId,omitempty"`
	CoverColumnID   string       `json:"coverColumnId,omitempty"`
	VisibleColumns  []string     `json:"visibleColumns,omitempty"`
}

// DefaultTableView is the in-memory table view reported for a database that
// has never saved one.
func DefaultTableView() DatabaseView {
	return DatabaseView{
		ID:      DefaultTableViewID,
		Name:    "Table",
		Type:    ViewTypeTable,
		Filters: []ViewFilter{},
		Sorts:   []ViewSort{},
	}
}

// EffectiveViews returns the saved views, or the default table view when the
// database has none. Filters and sorts are always arrays, so an older or
// hand-edited document cannot hand the frontend a null list. It never mutates
// the document on disk.
func (d DatabaseDoc) EffectiveViews() []DatabaseView {
	if len(d.Views) == 0 {
		return []DatabaseView{DefaultTableView()}
	}
	views := make([]DatabaseView, len(d.Views))
	copy(views, d.Views)
	for i := range views {
		if views[i].Filters == nil {
			views[i].Filters = []ViewFilter{}
		}
		if views[i].Sorts == nil {
			views[i].Sorts = []ViewSort{}
		}
	}
	return views
}

// EffectiveDefaultViewID returns DefaultViewID when it names one of the
// effective views, and the first view otherwise.
func (d DatabaseDoc) EffectiveDefaultViewID() string {
	if len(d.Views) > 0 {
		for _, view := range d.Views {
			if view.ID == d.DefaultViewID {
				return view.ID
			}
		}
		return d.Views[0].ID
	}
	return DefaultTableViewID
}

// NormalizeViews fills in the in-memory default view and repairs a dangling
// default view ID. Callers must not save the result unless the user actually
// changed something.
func (d *DatabaseDoc) NormalizeViews() {
	d.Views = d.EffectiveViews()
	d.DefaultViewID = d.EffectiveDefaultViewID()
}
