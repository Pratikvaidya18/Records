// Line icon per MENU_CONFIG screen id (visual only; labels stay from MENU_CONFIG).
export const SCREEN_ICON = {
  'ADM-TOUR-01': 'sparkle', PUB01: 'home', PUB02: 'card', PUB03: 'globe', PUB04: 'lock', PUB05: 'sparkle', PUB06: 'help',
  HOME01: 'home', HOME02: 'grid', HOME03: 'queue', HOME04: 'approval',
  ORG01: 'buildings', ORG02: 'profile', ORG03: 'pin', ORG04: 'users',
  RUN01: 'sliders', RUN02: 'scale', RUN03: 'upload', RUN04: 'search', RUN05: 'shuffle', RUN06: 'template',
  RUN07: 'tag', RUN08: 'shield', RUN09: 'message', RUN10: 'sparkle', RUN11: 'file', RUN12: 'approval',
  RUN13: 'cpu', RUN14: 'eye', RUN15: 'send',
  RET01: 'calendar', RET02: 'edit', RET03: 'bell',
  REP01: 'folder', REP02: 'briefcase',
  CON01: 'briefcase', CON02: 'shuffle', CTR01: 'truck', CTR02: 'users',
  KAR01: 'inbox', KAR02: 'life',
  GOV01: 'layout', GOV02: 'book', GOV03: 'flask', GOV04: 'rocket', GOV05: 'settings',
  ADM01: 'text', ADM02: 'tag', ADM03: 'card', ADM04: 'lock', ADM05: 'activity',
};
export const iconFor = id => SCREEN_ICON[id] || 'file';
