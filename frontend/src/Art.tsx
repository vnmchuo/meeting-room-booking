const paths = {
  search: 'M21 21l-5-5 M18 10.5A7.5 7.5 0 1 1 3 10.5a7.5 7.5 0 1 1 15 0',
  calendar: 'M3 7q0-2 2-2h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2z M7 3v4m10-4v4M3 10h18M7 14h2m4 0h2M7 17h2',
  bell: 'M4 17q2-3 2-7a6 6 0 0 1 12 0q0 4 2 7z M10 20q2 2 4 0M12 2v2',
  rooms: 'M3 21h18M5 21V4q0-1 1-1h10v18M16 6h3v15M12 12v1',
  chart: 'M4 20v-7h3v7zM11 20V4h3v16zM18 20V9h3v11z',
  logout: 'M10 4H4v16h6M9 12h12m-5-5 5 5-5 5',
  globe: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18',
  people: 'M14 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0M2 20q0-6 8-6t8 6M17 5q5 3 0 6m2 4q3 1 3 5',
  arrow: 'M4 12h16m-6-6 6 6-6 6',
  close: 'M6 6l12 12M18 6 6 18',
  plus: 'M5 12h14M12 5v14',
  repeat: 'M4 11V9q0-3 3-3h12m-3-3 3 3-3 3M20 13v2q0 3-3 3H5m3 3-3-3 3-3',
  check: 'M4 12l5 5L20 6',
  refresh: 'M20 10a8 8 0 1 0-1 6M20 4v6h-6',
  menu: 'M3 6h18M3 12h18M3 18h18',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2',
}
export type IconName = keyof typeof paths
export function Icon({ name, size = 19 }: { name: IconName; size?: number }) {
  return <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" fill="none"
    stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
    <path d={paths[name]} />
  </svg>
}

export function Brand() {
  return <div className="brand">
    <svg aria-hidden="true" width="34" height="36" viewBox="0 0 34 36">
      <path fill="#414de3" d="M1 9 17 1l16 8v18l-6 3V13L17 8 7 13v17l-6-3Z"/>
      <path fill="#414de3" d="M11 15l12-5v20l-12 5Z"/>
      <circle cx="19" cy="22" r="1.35" fill="white"/>
    </svg>Roomline
  </div>
}

// Decorative miniature, independent of capacity and room features.
export function RoomArt({ id }: { id: number }) {
  const palettes = [
    ['#faeee2','#f2ceae','#eaa474','#ac5c41','#694348'],
    ['#e9edff','#c6d2fc','#98aaf4','#576bd1','#313b78'],
    ['#e2f4ef','#b3e2d9','#71bcae','#327f76','#244d53'],
  ]
  const [bg, wall, accent, chair, ink] = palettes[id % palettes.length]
  return <svg className="art" viewBox="0 0 400 190" aria-hidden="true" style={{ background: bg }}>
    <ellipse cx="201" cy="166" rx="162" ry="11" fill={ink} opacity=".08"/>
    <path d="M57 153V49L151 22v124Z" fill={wall}/>
    <path d="M151 22h146l47 34v97l-193-7Z" fill="white" opacity=".74"/>
    <path d="M297 22l47 34v97l-47-7Z" fill={wall}/>
    <path d="M57 153l94-10h146l47 10-67 14H115Z" fill={accent} opacity=".42"/>
    <path d="M68 61l70-20v68l-70 11Z" fill="white"/>
    <path d="M72 64l62-18v59l-62 10Z" fill={bg}/>
    <path d="M72 97l18-18 12 9 32-25v42l-62 10Z" fill={accent} opacity=".38"/>
    <path d="M92 56v56m22-62v59" stroke="white" strokeWidth="4"/>
    <rect x="181" y="45" width="91" height="52" rx="4" fill={ink}/>
    <rect x="185" y="49" width="83" height="44" rx="2" fill={chair}/>
    <path d="M185 93l47-44h24l-47 44Z" fill="white" opacity=".09"/>
    <path d="M213 71h27m-21 5h15" stroke="white" strokeWidth="2" opacity=".65"/>
    <path d="M222 22v19m-54-19v34" stroke={ink} strokeWidth="1.5"/>
    <path d="M154 60a14 12 0 0 1 28 0Z" fill={ink}/>
    <g fill="#438c75">
      <path d="M312 132q-33-13-30-33 21 1 30 33M311 130q22-9 21-34-18 1-21 34"/>
      <path d="M312 134q-20-33-5-55 14 22 5 55" fill="#67af8a"/>
      <path d="M309 132q-6-26 13-47 2 28-13 47" fill="#287867"/>
    </g>
    <path d="M297 128h28l-4 24h-20Z" fill="white"/>
    <path d="M311 128h14l-4 24h-10Z" fill={wall}/>
    {[140, 193, 246].map(x => <rect key={x} x={x} y="97" width="34" height="37" rx="8" fill={chair}/>)}
    <path d="M128 128l-4 29m147-29 4 29M211 123v29" stroke={ink} strokeWidth="6"/>
    <path d="M105 121h189v7l-8 5H114l-9-5Z" fill={accent}/>
    <path d="M105 121l49-12h99l41 12-9 5H114Z" fill="white"/>
    <path d="M185 116l-6-17h27l5 17h7v2h-33Z" fill={ink}/>
    <circle cx="195" cy="108" r="1.7" fill="white"/>
    {[0, 1, 2].map(i => <g key={i} transform={'translate(' + (105 + i*67) + ' 0)'}>
      <path d="M6 144l-4 21m32-21 4 21" stroke={ink} strokeWidth="3"/>
      <rect x="1" y="136" width="44" height="10" rx="5" fill={ink}/>
      <rect x="0" y="115" width="38" height="30" rx="8" fill={chair}/>
      <path d="M5 119h24q5 0 5 6" stroke="white" opacity=".26" strokeWidth="2" fill="none"/>
    </g>)}
  </svg>
}
