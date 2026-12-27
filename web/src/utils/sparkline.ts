import uPlot from 'uplot';
import 'uplot/dist/uPlot.min.css';

const height = 56;
// Two minutes at Docker's one sample per second.
const maxPoints = 120;

// Draws a small live chart in `target`, one line per color token. Samples
// live in a bounded buffer here, outside React. The y axis starts at 0 and
// covers at least `minTop`, so an idle container doesn't look busy.
export function createSparkline(target: HTMLElement, colors: string[], minTop: number) {
    const data: number[][] = [[], ...colors.map(() => [])];
    const chart = new uPlot(
        {
            width: target.clientWidth,
            height,
            padding: [4, 0, 4, 0],
            cursor: { show: false },
            legend: { show: false },
            axes: [{ show: false }, { show: false }],
            scales: {
                y: { range: (_chart, _min, max) => [0, Math.max((max ?? 0) * 1.1, minTop)] },
            },
            series: [
                {},
                ...colors.map((color) => ({
                    width: 2,
                    points: { show: false },
                    // Read on every draw so the chart follows the theme picker.
                    stroke: () => getComputedStyle(target).getPropertyValue(color),
                })),
            ],
        },
        data as uPlot.AlignedData,
        target,
    );

    const resize = new ResizeObserver(() => chart.setSize({ width: target.clientWidth, height }));
    resize.observe(target);

    return {
        push(seconds: number, ...values: number[]) {
            [seconds, ...values].forEach((value, index) => {
                data[index].push(value);
                if (data[index].length > maxPoints) data[index].shift();
            });
            chart.setData(data as uPlot.AlignedData);
        },
        destroy() {
            resize.disconnect();
            chart.destroy();
        },
    };
}
