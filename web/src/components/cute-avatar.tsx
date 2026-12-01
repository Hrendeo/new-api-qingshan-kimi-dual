import { useState } from 'react'

const palettes = [
  ['#e6eafa', '#faf9ff', '#6d6f9d'],
  ['#f5ebdc', '#fffaf0', '#a78057'],
  ['#e0eee8', '#f7fffa', '#598a76'],
  ['#f4e5e9', '#fff8fa', '#b77f91'],
  ['#e4edf4', '#f8fcff', '#648ca8'],
]
// One drawing per page visit: navigation and dropdown renders keep the same face.
let visitSeed: number | undefined
export function CuteAvatar({ className = '' }: { className?: string }) {
  const [seed] = useState(
    () => visitSeed ?? (visitSeed = Math.floor(Math.random() * 100000))
  )
  const [background, face, accent] = palettes[seed % palettes.length]
  const animal = Math.floor(seed / 5) % 3
  return (
    <svg
      viewBox='0 0 64 64'
      aria-hidden='true'
      className={className}
      style={{ borderRadius: '50%', flexShrink: 0 }}
    >
      <circle cx='32' cy='32' r='32' fill={background} />
      {animal === 0 && (
        <>
          <path d='M14 29 13 12 28 23M36 23 51 12 50 30' fill={face} />
          <path
            d='m17 22-1-6 7 7m18 0 7-7-1 6'
            stroke={accent}
            strokeWidth='3'
            strokeLinecap='round'
          />
        </>
      )}
      {animal === 1 && (
        <>
          <ellipse
            cx='22'
            cy='19'
            rx='7'
            ry='16'
            transform='rotate(-12 22 19)'
            fill={face}
          />
          <ellipse
            cx='42'
            cy='19'
            rx='7'
            ry='16'
            transform='rotate(12 42 19)'
            fill={face}
          />
          <path
            d='m21 8 2 14m20-14-2 14'
            stroke={accent}
            strokeWidth='3'
            strokeLinecap='round'
          />
        </>
      )}
      {animal === 2 && (
        <>
          <circle cx='17' cy='21' r='10' fill={accent} />
          <circle cx='47' cy='21' r='10' fill={accent} />
        </>
      )}
      <ellipse cx='32' cy='37' rx='23' ry='21' fill={face} />
      <ellipse cx='18' cy='40' rx='5' ry='3' fill={accent} opacity='.22' />
      <ellipse cx='46' cy='40' rx='5' ry='3' fill={accent} opacity='.22' />
      <ellipse cx='24' cy='34' rx='2' ry='3' fill='#34363e' />
      <ellipse cx='40' cy='34' rx='2' ry='3' fill='#34363e' />
      <path d='m29 40 3 3 3-3' fill={accent} />
      <path
        d='M26 45q3 4 6 0 3 4 6 0'
        fill='none'
        stroke='#55505b'
        strokeWidth='1.5'
        strokeLinecap='round'
      />
      <path
        d='m48 8 1.5 3.5L53 13l-3.5 1.5L48 18l-1.5-3.5L43 13l3.5-1.5Z'
        fill={accent}
      />
    </svg>
  )
}
