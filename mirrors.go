package main

import "strings"

// MirrorSite is one mirror of the distribution ISOs. "official" is the
// virtual site whose Root is empty: each distro falls back to its own
// Origin URL. The built-in sites are the well-known Chinese mirrors listed
// by MirrorZ (mirrorz.org); their directory layout mirrors the official one
// almost everywhere, so a distro only stores the path suffix under the
// site root (combined-URL approach) instead of a full URL per mirror.
type MirrorSite struct {
	ID   string // stable id, also used as the key in Distro.MirrorPaths
	Name string // literal name (custom sites); built-ins translate Key
	Key  string // i18n key for the display name ("" for custom sites)
	Root string // site root, e.g. https://mirrors.tuna.tsinghua.edu.cn/
	// Template is set only for custom sites: the id of a built-in site whose
	// per-distro path table this mirror copies (custom mirrors usually serve
	// the same directory layout as the site they replicate).
	Template string
}

var mirrorSites = []MirrorSite{
	{ID: "official", Key: "mirror.official", Root: ""},
	{ID: "tuna", Key: "site.tuna", Root: "https://mirrors.tuna.tsinghua.edu.cn/"},
	{ID: "aliyun", Key: "site.aliyun", Root: "https://mirrors.aliyun.com/"},
	{ID: "ustc", Key: "site.ustc", Root: "https://mirrors.ustc.edu.cn/"},
	{ID: "huawei", Key: "site.huawei", Root: "https://mirrors.huaweicloud.com/"},
	{ID: "tencent", Key: "site.tencent", Root: "https://mirrors.cloud.tencent.com/"},
	{ID: "volces", Key: "site.volces", Root: "https://mirrors.volces.com/"},
}

// customMirrors holds user-added sites (from config.json) in display order.
var customMirrors []MirrorSite

// disabledMirrors holds site ids the user turned off in the settings page.
var disabledMirrors = map[string]bool{}

// allSites returns the built-in sites plus the user's custom mirrors.
func allSites() []MirrorSite {
	out := make([]MirrorSite, 0, len(mirrorSites)+len(customMirrors))
	out = append(out, mirrorSites...)
	out = append(out, customMirrors...)
	return out
}

// enabledSites filters out mirrors the user disabled (official is always on).
func enabledSites() []MirrorSite {
	out := allSites()
	if len(disabledMirrors) == 0 {
		return out
	}
	kept := out[:0]
	for _, s := range out {
		if s.ID != "official" && disabledMirrors[s.ID] {
			continue
		}
		kept = append(kept, s)
	}
	return kept
}

// displayName is the name shown in the 镜像源 dropdown.
func (s MirrorSite) displayName() string {
	if s.Key != "" {
		return T(s.Key)
	}
	return s.Name
}

func mirrorSiteByID(id string) (MirrorSite, bool) {
	for _, s := range enabledSites() {
		if s.ID == id {
			return s, true
		}
	}
	return MirrorSite{}, false
}

// mirrorSiteByDisplay resolves a dropdown label back to a site. It matches
// the localized display name first, then the literal Name (custom sites).
func mirrorSiteByDisplay(name string) (MirrorSite, bool) {
	for _, s := range enabledSites() {
		if s.displayName() == name || s.Name == name {
			return s, true
		}
	}
	return MirrorSite{}, false
}

// mirrorRoot returns the base URL of this distro's files on the given
// mirror site: the site root plus the distro-specific path suffix. For the
// official site it returns the distro's own Origin. It returns "" when the
// site does not mirror this distro.
func (d *Distro) mirrorRoot(siteID string) string {
	if siteID == "" || siteID == "official" {
		return d.Origin
	}
	site, ok := mirrorSiteByID(siteID)
	if !ok {
		return ""
	}
	key := siteID
	if site.Template != "" {
		key = site.Template // custom mirror copies the template's path table
	}
	p := d.MirrorPaths[key]
	if p == "" {
		return ""
	}
	return site.Root + strings.Trim(p, "/") + "/"
}

// hasMirror reports whether the distro is carried by the given site.
func (d *Distro) hasMirror(siteID string) bool {
	return d.mirrorRoot(siteID) != ""
}

// mirrorOptions lists the display names of the mirror sites usable for this
// distro (official first, then the sites that actually carry it).
func (d *Distro) mirrorOptions() []string {
	var names []string
	for _, s := range enabledSites() {
		if d.mirrorRoot(s.ID) != "" {
			names = append(names, s.displayName())
		}
	}
	return names
}

// mirrorSiteIDForOption maps a dropdown label to its site id for this distro.
func (d *Distro) mirrorSiteIDForOption(display string) string {
	for _, s := range enabledSites() {
		if d.mirrorRoot(s.ID) != "" && (s.displayName() == display || s.Name == display) {
			return s.ID
		}
	}
	return ""
}

// mirrorHelpURL returns the MirrorZ help page for a distro (help.mirrorz.org),
// falling back to the hub page when the distro has no dedicated page. The
// slugs mirror distro ids except for arch/alma/centos.
func mirrorHelpURL(distroID string) string {
	slug := map[string]string{
		"arch":   "archlinux",
		"alma":   "almalinux",
		"centos": "centos",
	}[distroID]
	if slug == "" {
		slug = distroID
	}
	return "https://help.mirrorz.org/" + slug + "/"
}
