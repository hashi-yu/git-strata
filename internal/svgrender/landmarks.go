package svgrender

import (
	"fmt"

	"github.com/hashimoto/git-strata/internal/model"
)

func (t theme) landmark(l model.Landmark, x, y, bottom, intensity float64) string {
	var body string
	switch l.Kind {
	case model.LandmarkVolcano:
		body = fmt.Sprintf(`<g transform="scale(%.2f)">
<g fill="%s"><circle cx="4" cy="-30" r="6.5" opacity=".28"/><circle cx="13" cy="-39" r="9" opacity=".2"/><circle cx="25" cy="-45" r="10.5" opacity=".13"/><circle cx="-1" cy="-24" r="4.5" opacity=".34"/></g>
<path d="M-24 3 Q-10.5 -8 -7.5 -18 H7.5 Q10.5 -8 24 3Z" fill="#4A3F3A" stroke="%s" stroke-opacity=".55"/>
<g fill="%s"><ellipse cy="-18" rx="7.5" ry="2.6"/><path d="M-5 -17 Q-1 -10 1 -6 Q4 -12 5 -17Z"/><circle cx="6" cy="-33" r="1.1"/></g>
<g fill="%s"><ellipse cy="-18" rx="4" ry="1.4"/><circle cx="-3" cy="-27" r="1.4"/></g></g>`, .78+.42*intensity, t.smoke, t.contour, t.lava, t.lavaGlow)
	case model.LandmarkMagmaChamber:
		h := bottom - y - 12
		body = fmt.Sprintf(`<ellipse cy="%.1f" rx="36" ry="22" fill="url(#gs-magma)"/><path d="M-1.5 0 L-4 %.1f h8 L1.5 0Z" fill="%s" opacity=".32"/>`, h+4, h, t.lava)
	case model.LandmarkFault:
		h := bottom - y - 6
		d := fmt.Sprintf("M4 8 L9 %.1f 14 %.1f 8 %.1f 15 %.1f", h*.28, h*.52, h*.78, h)
		body = fmt.Sprintf(`<g fill="none"><path d="%s" stroke="%s" stroke-width="2.1" opacity=".45"/><path d="%s" stroke="%s" stroke-dasharray="4 2" opacity=".75"/></g>`, d, t.lava, d, t.contour)
	case model.LandmarkFossil:
		x -= 19
		y = bottom - 14
		if l.Trilobite {
			body = fmt.Sprintf(`<g transform="rotate(-12)" stroke="%s"><ellipse rx="6.5" ry="8.5" fill="#1F1A17" fill-opacity=".32"/><path d="M-5.5 -2.5 Q0 -5 5.5 -2.5 M-6 .5 Q0 -1.5 6 .5 M-5 3.5 Q0 1.8 5 3.5 M0 -6.5 V6.5" fill="none"/></g>`, t.fossilStroke)
		} else {
			body = fmt.Sprintf(`<circle r="8.5" fill="#1F1A17" opacity=".34"/><path d="M0 0 C2 -2 4 0 3 2.5 C1.5 5.5 -3.5 5.5 -5 2 C-7 -2.5 -3.5 -7.5 2 -7 C7 -6.5 9 -1 6.5 4.5 M2 -7 l-.5 2.8 M6.5 -3 L4 -2 M-5 2 l2.2 -.8 M-3.5 -5.2 l1.5 2" fill="none" stroke="%s" stroke-width="1.25"/>`, t.fossilStroke)
		}
	case model.LandmarkSurveyRig:
		body = fmt.Sprintf(`<path d="M-7 1 L-2 -21 H2 L7 1 M-5 -6 H5 M-3.6 -13 H3.6" stroke="%s" fill="none"/><path d="M0 -21 V11" stroke="%s" stroke-dasharray="2 2"/><circle cy="-23" r="2" fill="%s"/>`, t.text, t.accent, t.accent)
	case model.LandmarkCloud:
		body = fmt.Sprintf(`<g fill="%s" opacity=".88" stroke="%s" stroke-width=".7"><path d="M-14 -24 a5 5 0 0 1 5 -5 a7 7 0 0 1 13 -1 a5 5 0 0 1 6 6Z"/><path d="M10 -34 a3.5 3.5 0 0 1 3.5 -3.5 a5 5 0 0 1 9 -.5 a3.5 3.5 0 0 1 4 4Z" opacity=".65"/></g>`, t.cloudFill, t.border)
	case model.LandmarkPineGrove:
		body = fmt.Sprintf(`<path d="M-7 1 v-5 M7 1 v-5" stroke="#5C4033" stroke-width="1.5"/><path d="M-7 -13 l-5 11 h10Z" fill="%s"/><path d="M7 -16 l-5 13 h10Z" fill="%s"/>`, t.treeDark, t.treeLight)
	case model.LandmarkGlacier:
		body = `<path d="M-24 2 L-9 -14 -4 -9 3 -22 22 2Z" fill="#B3D6E8" stroke="#79A7BD"/><path d="M-14 -8 L-9 -14 -4 -9 3 -22 13 -9 6 -12 3 -8 -1 -12 -5 -5 -9 -10Z" fill="#F6FCFF"/><path d="M3 -8 L9 1 H2Z" fill="#82B4CD"/>`
	}
	return fmt.Sprintf(`<g class="diorama-%s" transform="translate(%.1f %.1f)">%s</g>`, l.Kind, x, y, body)
}
