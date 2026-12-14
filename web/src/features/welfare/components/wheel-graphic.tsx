/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Sparkles } from 'lucide-react'
import type { Ref } from 'react'
import { useTranslation } from 'react-i18next'

interface WheelGraphicProps {
  segments: string[]
  weights: number[]
  ref: Ref<SVGSVGElement>
}

const PRIZE_COLORS = [
  '#fb7185',
  '#fbbf24',
  '#f97316',
  '#e879f9',
  '#38bdf8',
  '#a3e635',
]

const EMPTY_COLORS = ['#fff7e6', '#ffedd5']

function pointOnWheel(radius: number, angle: number) {
  const radians = (angle * Math.PI) / 180
  return {
    x: 200 + radius * Math.sin(radians),
    y: 200 - radius * Math.cos(radians),
  }
}

function createSectorPath(startAngle: number, endAngle: number) {
  const start = pointOnWheel(168, startAngle)
  const end = pointOnWheel(168, endAngle)
  const largeArc = endAngle - startAngle > 180 ? 1 : 0
  return `M 200 200 L ${start.x} ${start.y} A 168 168 0 ${largeArc} 1 ${end.x} ${end.y} Z`
}

export function WheelGraphic(props: WheelGraphicProps) {
  const { t } = useTranslation()
  const totalWeight = props.weights.reduce((total, weight) => total + weight, 0)
  const segmentAngles = props.weights.map((weight) => (weight * 360) / totalWeight)
  const lightAngles = Array.from({ length: 32 }, (_, index) => index * 11.25)

  return (
    <div className='relative isolate aspect-square w-full overflow-hidden rounded-[1.75rem] border border-fuchsia-200/20 bg-[radial-gradient(circle_at_50%_45%,#a855f7_0%,#6d28d9_42%,#2e1065_100%)] p-3 shadow-[0_24px_70px_-28px_rgba(88,28,135,0.85)] sm:p-5'>
      <Sparkles
        aria-hidden='true'
        className='absolute left-[12%] top-[18%] size-5 fill-amber-200 text-amber-100'
      />
      <Sparkles
        aria-hidden='true'
        className='absolute right-[13%] top-[26%] size-4 fill-amber-200 text-amber-100'
      />
      <Sparkles
        aria-hidden='true'
        className='absolute bottom-[16%] left-[17%] size-4 fill-pink-200 text-pink-100'
      />
      <div className='absolute inset-[5%] rounded-full bg-fuchsia-500/25 blur-2xl' />
      <div className='absolute inset-[5%] rounded-full border-[3px] border-fuchsia-200/70 shadow-[0_0_22px_rgba(251,207,232,0.65),inset_0_0_18px_rgba(251,207,232,0.4)]' />

      <svg
        ref={props.ref}
        aria-label={t('Lucky wheel with {{count}} prize sections', {
          count: props.segments.length,
        })}
        className='relative z-10 size-full origin-center overflow-visible'
        role='img'
        viewBox='0 0 400 400'
      >
        <defs>
          <radialGradient id='welfare-wheel-hub' cx='35%' cy='28%'>
            <stop offset='0%' stopColor='#fff7ad' />
            <stop offset='48%' stopColor='#fbbf24' />
            <stop offset='100%' stopColor='#f97316' />
          </radialGradient>
          <filter
            height='200%'
            id='welfare-wheel-glow'
            width='200%'
            x='-50%'
            y='-50%'
          >
            <feGaussianBlur result='blur' stdDeviation='2.5' />
            <feMerge>
              <feMergeNode in='blur' />
              <feMergeNode in='SourceGraphic' />
            </feMerge>
          </filter>
        </defs>

        <circle cx='200' cy='200' fill='#fbbf24' r='190' />
        <circle cx='200' cy='200' fill='#fff7ed' r='179' />
        <circle cx='200' cy='200' fill='#7c2d92' r='173' />

        {props.segments.map((label, index) => {
          if (segmentAngles[index] <= 0) return null

          const startAngle = segmentAngles
            .slice(0, index)
            .reduce((total, angle) => total + angle, 0)
          const endAngle = startAngle + segmentAngles[index]
          const middleAngle = startAngle + segmentAngles[index] / 2
          const labelPosition = pointOnWheel(111, middleAngle)
          const labelRotation =
            middleAngle > 90 && middleAngle < 270
              ? middleAngle + 180
              : middleAngle
          const isEmpty = label === t('No prize')
          const fill = isEmpty
            ? EMPTY_COLORS[index % EMPTY_COLORS.length]
            : PRIZE_COLORS[index % PRIZE_COLORS.length]
          const labelLength = Math.max(4, Math.min(label.length, 10))
          const fontSize = Math.max(9, Math.min(15, 88 / labelLength))

          return (
            <g key={`${startAngle}-${label}`}>
              {props.weights[index] === totalWeight ? (
                <circle cx='200' cy='200' r='168' fill={fill} stroke='#f97316' strokeWidth='3' />
              ) : (
                <path
                  d={createSectorPath(startAngle, endAngle)}
                  fill={fill}
                  stroke='#f97316'
                  strokeWidth='3'
                />
              )}
              <text
                dominantBaseline='middle'
                fill={isEmpty ? '#9a3412' : '#fff'}
                fontSize={fontSize}
                fontWeight='800'
                paintOrder='stroke'
                stroke={isEmpty ? '#fff7ed' : '#7c2d12'}
                strokeLinejoin='round'
                strokeWidth='2.5'
                textAnchor='middle'
                transform={`rotate(${labelRotation} ${labelPosition.x} ${labelPosition.y})`}
                x={labelPosition.x}
                y={labelPosition.y}
              >
                <title>{label}</title>
                {label.length > 10 ? `${label.slice(0, 9)}…` : label}
              </text>
            </g>
          )
        })}

        <circle
          cx='200'
          cy='200'
          fill='none'
          r='171'
          stroke='#fff7ed'
          strokeWidth='3'
        />
        <circle
          cx='200'
          cy='200'
          fill='none'
          r='181'
          stroke='#fef3c7'
          strokeWidth='2'
        />

        {lightAngles.map((angle, index) => {
          const point = pointOnWheel(185, angle)
          const isBright = index % 2 === 0
          return (
            <g
              key={angle}
              filter={isBright ? 'url(#welfare-wheel-glow)' : undefined}
            >
              <circle
                cx={point.x}
                cy={point.y}
                fill={isBright ? '#fff7ad' : '#fff'}
                r={isBright ? 5 : 3.5}
              />
            </g>
          )
        })}

        <circle cx='200' cy='200' fill='#fff' r='37' />
        <circle cx='200' cy='200' fill='url(#welfare-wheel-hub)' r='31' />
        <circle
          cx='200'
          cy='200'
          fill='none'
          r='29'
          stroke='#fff7ed'
          strokeOpacity='0.8'
          strokeWidth='1.5'
        />
        <g
          fill='none'
          stroke='#7c2d12'
          strokeLinecap='round'
          strokeLinejoin='round'
          strokeWidth='2'
          transform='translate(188 188)'
        >
          <path d='M20 12v10H4V12' />
          <path d='M2 7h20v5H2z' />
          <path d='M12 22V7' />
          <path d='M12 7H7.5a2.5 2.5 0 1 1 2.5-2.5C10 6.5 12 7 12 7Z' />
          <path d='M12 7h4.5a2.5 2.5 0 1 0-2.5-2.5C14 6.5 12 7 12 7Z' />
        </g>
      </svg>

      <div
        aria-hidden='true'
        className='absolute left-1/2 top-0 z-20 -translate-x-1/2 drop-shadow-[0_3px_3px_rgba(0,0,0,0.45)]'
      >
        <svg height='22' viewBox='0 0 32 38' width='28'>
          <path
            d='M2 2h28L16 36 2 2Z'
            fill='#fb315f'
            stroke='#fff'
            strokeWidth='2'
          />
          <path d='M7 5h18L16 25 7 5Z' fill='#ff8097' />
        </svg>
      </div>
    </div>
  )
}
