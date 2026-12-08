package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/kry-oss/dave-cli2/internal/api"
)

// ── focus constants (also used in environments.go key handler) ─────────────────

const (
	createEnvFieldID     = iota // text field
	createEnvFieldType          // combobox (same UX as env field in create-mapping modal)
	createEnvFieldButton        // Create / Clone button (right of type row)
	createEnvFieldAttrs         // attribute list (same UX as Info tab)

	maxTypeDropdownItems = 6
	maxModalAttrVisible  = 6
)

// ── modal struct ──────────────────────────────────────────────────────────────

type envCreateModal struct {
	isClone     bool
	sourceEnvID string // display only (clone)

	// ID field — raw string + caret position (like branch field in mappings modal)
	id          string
	idPos       int
	existingIDs []string // checked for duplicate validation

	// Type combobox
	typeFilter     string
	typeAll        []api.EnvironmentType
	typeCursor     int
	typeListOffset int
	typeDropdown   bool
	typeSelected   string // selected type ID
	typesLoading   bool

	// Attribute list — same struct and UX as Info tab
	attrs        []envAttrEntry
	attrCursor   int
	attrOffset   int
	attrsLoading bool // clone only: waiting for source attrs
	attrEditing  bool
	attrEditKey  bool
	attrInput    textinput.Model

	focused int // one of createEnvField*

	saving       bool
	err          error
	hasAdminRole bool
}

func newEnvCreateModal(existingIDs []string) *envCreateModal {
	attrIn := textinput.New()
	attrIn.Prompt = ""
	return &envCreateModal{
		existingIDs:  existingIDs,
		typesLoading: true,
		attrInput:    attrIn,
		focused:      createEnvFieldID,
	}
}

func newEnvCloneModal(src api.Environment, existingIDs []string, attrsLoaded bool, attrs []envAttrEntry) *envCreateModal {
	m := newEnvCreateModal(existingIDs)
	m.isClone = true
	m.sourceEnvID = src.ID
	if attrsLoaded {
		cloned := make([]envAttrEntry, len(attrs))
		copy(cloned, attrs)
		for i := range cloned {
			cloned[i].isNew = true
			cloned[i].deleted = false
			cloned[i].originalKey = ""
			cloned[i].original = ""
		}
		m.attrs = cloned
	} else {
		m.attrsLoading = true
	}
	return m
}

// setEnvTypes is called when types have loaded.
// For clone it also pre-selects the cursor to the source environment type.
func (m *envCreateModal) setEnvTypes(types []api.EnvironmentType, sourceTypeID string) {
	m.typeAll = types
	m.typesLoading = false
	if sourceTypeID != "" {
		m.typeSelected = sourceTypeID
		for i, t := range types {
			if t.ID == sourceTypeID {
				m.typeCursor = i
				break
			}
		}
	}
}

func (m *envCreateModal) filteredTypes() []api.EnvironmentType {
	if m.typeFilter == "" {
		return m.typeAll
	}
	q := strings.ToLower(m.typeFilter)
	var out []api.EnvironmentType
	for _, t := range m.typeAll {
		if strings.Contains(strings.ToLower(t.ID), q) || strings.Contains(strings.ToLower(t.Name), q) {
			out = append(out, t)
		}
	}
	return out
}

func (m *envCreateModal) isDuplicate() bool {
	if m.id == "" {
		return false
	}
	for _, e := range m.existingIDs {
		if e == m.id {
			return true
		}
	}
	return false
}

func (m *envCreateModal) isReady() bool {
	return strings.TrimSpace(m.id) != "" && m.typeSelected != "" && !m.isDuplicate()
}

func (m *envCreateModal) isLoading() bool {
	return m.typesLoading || m.attrsLoading || m.saving
}

// ── render ────────────────────────────────────────────────────────────────────

func renderEnvCreateModal(m *envCreateModal, spin spinner.Model, width int) string {
	inner := width - 2 // border eats 1 char each side

	const bgRedDupe = "\033[48;2;80;20;20m" // lighter red for duplicate ID bg

	modalTitle := "Create Environment"
	if m.isClone {
		modalTitle = fmt.Sprintf("Clone \"%s\"", m.sourceEnvID)
	}

	bg := colorDark
	fullLine := lipgloss.NewStyle().Background(bg).Width(inner)
	titleBar := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Background(colorBlue).Width(inner)

	ready := m.isReady()
	const labelW = 12

	rawPad := func(content string, visibleW int) string {
		pad := inner - visibleW
		if pad < 0 {
			pad = 0
		}
		return bgDark + content + strings.Repeat(" ", pad) + fgReset
	}

	blank := fullLine.Render("")
	var lines []string

	// ── Title ─────────────────────────────────────────────────────────────────
	lines = append(lines, titleBar.Render(" "+modalTitle))
	lines = append(lines, blank)

	// ── ID field ───────────────────────────────────────────────────────────────
	idFocused := m.focused == createEnvFieldID
	idLabel := "ID:"
	var idLabelFg, idInputBg string
	if idFocused {
		idLabelFg = fgWhite
	} else {
		idLabelFg = fgMuted
	}
	dup := m.isDuplicate()
	if dup {
		idInputBg = bgRedDupe
	} else {
		idInputBg = bgBar
	}
	var idText string
	idInputW := inner - labelW
	if idFocused {
		before := m.id[:m.idPos]
		after := m.id[m.idPos:]
		idText = before + "█" + after
	} else {
		idText = m.id
	}
	idTextVis := len(idText) // ASCII-safe since env IDs are alphanumeric
	if idFocused {
		idTextVis++ // account for the █ cursor
	}
	idPad := idInputW - idTextVis
	if idPad < 0 {
		idPad = 0
	}
	idContent := bgDark + idLabelFg + fmt.Sprintf("%-*s", labelW, idLabel) +
		idInputBg + fgWhite + idText + bgDark + strings.Repeat(" ", idPad)
	lines = append(lines, rawPad(idContent, inner))

	if dup {
		dupContent := bgDark + fgRed + fmt.Sprintf("%-*s", labelW, "") + "  ID already exists" + fgReset
		lines = append(lines, rawPad(dupContent, inner))
	}

	lines = append(lines, blank)

	// ── Type combobox ─────────────────────────────────────────────────────────
	typeFocused := m.focused == createEnvFieldType
	typeLabel := "Type:"
	var typeLabelFg string
	if typeFocused {
		typeLabelFg = fgWhite
	} else {
		typeLabelFg = fgMuted
	}

	typeInputW := inner - labelW
	var typeDisplayText string
	var typeCursorStr string
	var typeCursorW int
	if typeFocused && m.typeDropdown {
		typeDisplayText = m.typeFilter
	} else {
		typeDisplayText = m.typeSelected
	}
	if typeFocused {
		typeCursorStr = "█"
		typeCursorW = 1
	}
	typeTextPad := typeInputW - len(typeDisplayText) - typeCursorW
	if typeTextPad < 0 {
		typeTextPad = 0
	}

	var typeInputBg string
	if m.typesLoading {
		typeInputBg = bgBar
		typeDisplayText = spin.View() + " Loading..."
		typeTextPad = typeInputW - len(typeDisplayText)
		if typeTextPad < 0 {
			typeTextPad = 0
		}
		typeCursorStr = ""
	} else {
		typeInputBg = bgBar
	}

	typeContent := bgDark + typeLabelFg + fmt.Sprintf("%-*s", labelW, typeLabel) +
		typeInputBg + fgWhite + typeDisplayText + typeCursorStr + bgDark + strings.Repeat(" ", typeTextPad)
	lines = append(lines, rawPad(typeContent, inner))

	// Type dropdown rows
	if typeFocused && m.typeDropdown && !m.typesLoading {
		filtered := m.filteredTypes()
		indent := strings.Repeat(" ", labelW)
		itemTextW := typeInputW - 1

		end := m.typeListOffset + maxTypeDropdownItems
		if end > len(filtered) {
			end = len(filtered)
		}
		if len(filtered) == 0 {
			noMatch := fmt.Sprintf("%-*s", itemTextW, "  no matches")
			lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+noMatch+bgDark+fgReset)
		} else {
			for i, t := range filtered[m.typeListOffset:end] {
				idx := m.typeListOffset + i
				label := t.ID
				if t.Name != "" && t.Name != t.ID {
					label = t.ID + " (" + t.Name + ")"
				}
				itemText := fmt.Sprintf("%-*s", itemTextW, truncate(label, itemTextW))
				if idx == m.typeCursor {
					lines = append(lines, bgDark+indent+bgBlue+fgWhite+">"+itemText+bgDark+fgReset)
				} else {
					lines = append(lines, bgDark+indent+bgBar+fgWhite+" "+itemText+bgDark+fgReset)
				}
			}
		}
		if len(filtered) > maxTypeDropdownItems {
			scrollText := fmt.Sprintf("%-*s", itemTextW, fmt.Sprintf("  %d-%d / %d ↑↓", m.typeListOffset+1, end, len(filtered)))
			lines = append(lines, bgDark+indent+bgBar+fgMuted+" "+scrollText+bgDark+fgReset)
		}
	}

	lines = append(lines, blank)

	// ── Attributes ─────────────────────────────────────────────────────────────
	attrFocused := m.focused == createEnvFieldAttrs

	// Section header
	attrHeaderStyle := lipgloss.NewStyle().Bold(true).Foreground(colorWhite).Width(inner)
	if attrFocused {
		attrHeaderStyle = attrHeaderStyle.Foreground(colorBlue)
	}
	lines = append(lines, attrHeaderStyle.Render(" Attributes"))

	if m.attrsLoading {
		lines = append(lines, fullLine.Render(fgMuted+"  "+spin.View()+" Loading attributes..."+fgReset))
	} else {
		// Column widths
		keyW := 20
		for _, e := range m.attrs {
			if len(e.key)+2 > keyW {
				keyW = len(e.key) + 2
			}
		}
		if keyW > inner/2 {
			keyW = inner / 2
		}
		valW := inner - keyW - 4
		if valW < 5 {
			valW = 5
		}

		if len(m.attrs) > 0 {
			// Column header
			lines = append(lines, lipgloss.NewStyle().Bold(true).Foreground(colorMuted).Width(inner).
				Render(fmt.Sprintf("  %-*s  %s", keyW, "KEY", "VALUE")))

			// Clamp offset
			visibleRows := maxModalAttrVisible
			if m.attrOffset > m.attrCursor {
				m.attrOffset = m.attrCursor
			}
			if m.attrCursor >= m.attrOffset+visibleRows {
				m.attrOffset = m.attrCursor - visibleRows + 1
			}
			end := m.attrOffset + visibleRows
			if end > len(m.attrs) {
				end = len(m.attrs)
			}

			for i := m.attrOffset; i < end; i++ {
				e := m.attrs[i]
				isSelected := attrFocused && i == m.attrCursor

				var line string
				switch {
				case isSelected && m.attrEditing:
					if m.attrEditKey {
						inputView := m.attrInput.View()
						inputVisW := lipgloss.Width(inputView)
						pad := keyW - inputVisW
						if pad < 0 {
							pad = 0
						}
						line = "  " + inputView + strings.Repeat(" ", pad) +
							"  " + lipgloss.NewStyle().Foreground(colorWhite).Render(truncate(e.value, valW))
					} else {
						line = "  " + lipgloss.NewStyle().Foreground(colorWhite).Render(fmt.Sprintf("%-*s", keyW, truncate(e.key, keyW))) +
							"  " + m.attrInput.View()
					}

				case isSelected:
					line = lipgloss.NewStyle().Background(colorBlue).Foreground(colorWhite).Width(inner).
						Render(fmt.Sprintf("  %-*s  %s", keyW, truncate(e.key, keyW), truncate(e.value, valW)))

				case e.isNew:
					line = lipgloss.NewStyle().Width(inner).Render(
						"  " + lipgloss.NewStyle().Foreground(colorWhite).Render(fmt.Sprintf("%-*s", keyW, truncate(e.key, keyW))) +
							"  " + lipgloss.NewStyle().Foreground(colorYellow).Render(truncate(e.value, valW)),
					)

				default:
					line = lipgloss.NewStyle().Foreground(colorWhite).Width(inner).
						Render(fmt.Sprintf("  %-*s  %s", keyW, truncate(e.key, keyW), truncate(e.value, valW)))
				}
				lines = append(lines, line)
			}

			if len(m.attrs) > visibleRows {
				lines = append(lines, lipgloss.NewStyle().Foreground(colorMuted).Width(inner).
					Render(fmt.Sprintf("  %d-%d / %d", m.attrOffset+1, end, len(m.attrs))))
			}
		}

		if attrFocused {
			hintParts := fgMuted + "  [N]ew attribute"
			if len(m.attrs) > 0 {
				hintParts += "   ctrl+d delete"
			}
			lines = append(lines, fullLine.Render(hintParts+fgReset))
		}
	}

	// ── Error ──────────────────────────────────────────────────────────────────
	if m.err != nil {
		lines = append(lines, blank)
		errContent := bgDark + fgRed + fmt.Sprintf("  %v", m.err) + bgDark
		lines = append(lines, rawPad(errContent, inner))
	}

	// ── Insufficient rights warning ────────────────────────────────────────────
	if !m.hasAdminRole {
		lines = append(lines, blank)
		lines = append(lines, lipgloss.NewStyle().Background(colorDark).Foreground(colorRed).Width(inner).
			Render("  Insufficient rights, please contact the platform team!"))
	}

	// ── Create / Clone button (lower left) ────────────────────────────────────
	lines = append(lines, blank)
	btnFocused := m.focused == createEnvFieldButton
	var btnLabel string
	if m.saving {
		btnLabel = "  " + spin.View() + " Saving...  "
	} else if m.isClone {
		btnLabel = "  Clone  "
	} else {
		btnLabel = "  Create  "
	}
	var btnStr string
	switch {
	case !m.hasAdminRole:
		btnStr = bgDark + fgMuted + btnLabel + fgReset
	case btnFocused:
		btnStr = bgBlue + fgWhite + btnLabel + bgDark + fgReset
	case ready:
		btnStr = bgDark + fgWhite + btnLabel + fgReset
	default:
		btnStr = bgDark + fgMuted + btnLabel + fgReset
	}
	lines = append(lines, rawPad(btnStr, len(btnLabel)))

	// ── Footer ─────────────────────────────────────────────────────────────────
	const footerText = "esc to close"
	footerPad := inner - len(footerText)
	if footerPad < 0 {
		footerPad = 0
	}
	lines = append(lines, blank)
	lines = append(lines, fullLine.Render(strings.Repeat(" ", footerPad)+fgMuted+footerText+fgReset))

	body := strings.Join(lines, "\n")
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBlue).
		Background(bg).
		Padding(1, 0).
		Width(width - 2).
		Render(body)
}
