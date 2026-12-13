package apple_calendar

type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type multistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	Propstats []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Status string  `xml:"status"`
	Prop   davProp `xml:"prop"`
}

type davProp struct {
	DisplayName string          `xml:"displayname"`
	Principal   davHref         `xml:"current-user-principal"`
	Home        davHref         `xml:"calendar-home-set"`
	Resource    davResourceType `xml:"resourcetype"`
	Privileges  davPrivilegeSet `xml:"current-user-privilege-set"`
}

type davHref struct {
	Href string `xml:"href"`
}

type davResourceType struct {
	Calendar *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
}

type davPrivilegeSet struct {
	Items []davPrivilege `xml:"privilege"`
}

type davPrivilege struct {
	Write *struct{} `xml:"write"`
	All   *struct{} `xml:"all"`
}
