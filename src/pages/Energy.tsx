import energyData from '../../data/energy.json';
import type { EnergyConsumer, EnergyData } from '../types/energy';

const data = energyData as EnergyData;

// Home Assistant hands back raw sensor floats (gas arrives as 6.11999511719)
function formatUsage(value: number): string {
  const magnitude = Math.abs(value);
  return value.toFixed(magnitude >= 100 ? 0 : magnitude >= 10 ? 1 : 2);
}

const euros = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR' });

// Black-and-white pixel tiles, darkest first, drawn 1:1 so the panel shows
// them crisp instead of rounding to its grey levels
const DITHERS = [
  ['#'],
  ['#.', '.#'],
  ['####', '#...', '#...', '#...'],
  Array.from({ length: 6 }, (_, r) =>
    Array.from({ length: 6 }, (_, c) => ((c + r) % 6 < 2 ? '#' : '.')).join(''),
  ),
  ['##..', '##..', '....', '....'],
  ['#..', '...', '...'],
];
const OTHER_FILL = 'white';

/** Smaller consumers than this share of the total fold into "Other". */
const MIN_SHARE = 0.03;

interface Segment {
  name: string;
  usage: number;
  fill: string;
}

function segments(consumers: EnergyConsumer[], total: number): Segment[] {
  const sorted = [...consumers].sort((a, b) => b.usage - a.usage);
  const shown = sorted
    .filter(c => c.usage >= total * MIN_SHARE)
    .slice(0, DITHERS.length)
    .map((c, i) => ({ ...c, fill: `url(#dither-${i})` }));
  const other = total - shown.reduce((sum, c) => sum + c.usage, 0);
  return other > 0 ? [...shown, { name: 'Other', usage: other, fill: OTHER_FILL }] : shown;
}

function DitherDefs() {
  return (
    <svg width="0" height="0" className="absolute">
      <defs>
        {DITHERS.map((tile, i) => (
          <pattern
            key={i}
            id={`dither-${i}`}
            width={tile[0].length}
            height={tile.length}
            patternUnits="userSpaceOnUse"
          >
            <rect width={tile[0].length} height={tile.length} fill="white" />
            {tile.flatMap((row, y) =>
              [...row].map((px, x) =>
                px === '#' ? <rect key={`${x},${y}`} x={x} y={y} width="1" height="1" /> : null,
              ),
            )}
          </pattern>
        ))}
      </defs>
    </svg>
  );
}

function Breakdown({ consumers, total }: { consumers: EnergyConsumer[]; total: number }) {
  const parts = segments(consumers, total);
  let x = 0;

  return (
    <div className="px-6 py-4">
      <svg width="100%" height="40" shapeRendering="crispEdges" className="block border border-black">
        {parts.map((part, i) => {
          const width = (part.usage / total) * 100;
          const segment = (
            <g key={part.name}>
              <rect x={`${x}%`} width={`${width}%`} height="100%" fill={part.fill} />
              {i > 0 && <line x1={`${x}%`} x2={`${x}%`} y2="100%" stroke="black" />}
            </g>
          );
          x += width;
          return segment;
        })}
      </svg>
      <div className="grid grid-cols-3 gap-x-4 gap-y-1 mt-3">
        {parts.map(part => (
          <div key={part.name} className="flex items-center gap-2 text-sm">
            <svg width="16" height="16" shapeRendering="crispEdges" className="shrink-0">
              <rect x="0.5" y="0.5" width="15" height="15" fill={part.fill} stroke="black" />
            </svg>
            <span className="truncate">{part.name}</span>
            <span className="ml-auto tabular-nums">{formatUsage(part.usage)} kWh</span>
          </div>
        ))}
      </div>
    </div>
  );
}

export function Energy() {
  if (data.error || data.meters.length === 0) {
    return (
      <div className="flex items-center justify-center h-full">
        <div className="text-center p-8">
          <h2 className="text-xl font-bold mb-2">No energy data</h2>
          <p>{data.error ?? "Run 'npm run fetch-energy' to fetch data"}</p>
        </div>
      </div>
    );
  }

  const costs = data.meters.map(m => m.cost);
  const total = costs.every(c => c !== null) ? costs.reduce((a, c) => a + c!, 0) : null;
  const electricity = data.meters.find(m => m.label === 'Electricity');

  return (
    <div className="h-full w-full flex flex-col py-2 pl-1">
      <DitherDefs />
      <div className="flex-1 grid grid-flow-col auto-cols-fr gap-px bg-gray-400">
        {data.meters.map(meter => (
          <div key={meter.label} className="bg-white px-6 py-4 flex flex-col">
            <div className="flex items-baseline justify-between">
              <h3 className="text-2xl font-bold">{meter.label}</h3>
              <span className="text-sm text-gray-400">
                Updated{' '}
                {new Date(meter.lastUpdated).toLocaleTimeString('de-DE', {
                  hour: '2-digit',
                  minute: '2-digit',
                })}
              </span>
            </div>
            <div className="flex items-baseline gap-2 mt-auto">
              <span className="text-6xl font-bold tabular-nums">{formatUsage(meter.usage)}</span>
              <span className="text-2xl">{meter.unit}</span>
              {meter.cost !== null && (
                <span className="text-3xl tabular-nums ml-auto">{euros.format(meter.cost)}</span>
              )}
            </div>
          </div>
        ))}
      </div>
      {electricity && electricity.usage > 0 && data.consumers.length > 0 && (
        <div className="border-t border-gray-400">
          <Breakdown consumers={data.consumers} total={electricity.usage} />
        </div>
      )}
      {total !== null && (
        <div className="border-t border-gray-400 px-6 py-3 flex items-baseline justify-between">
          <span className="text-2xl font-bold">Today</span>
          <span className="text-4xl font-bold tabular-nums">{euros.format(total)}</span>
        </div>
      )}
    </div>
  );
}
