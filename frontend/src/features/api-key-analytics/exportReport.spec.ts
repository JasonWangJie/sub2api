import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Options } from 'html2canvas'
import { exportAnalyticsReport } from './exportReport'

const { capture, save } = vi.hoisted(() => ({ capture: vi.fn(), save: vi.fn() }))
vi.mock('html2canvas', () => ({ default: capture }))
vi.mock('file-saver', () => ({ saveAs: save }))

afterEach(() => {
  vi.restoreAllMocks()
  capture.mockReset()
  save.mockReset()
  document.body.replaceChildren()
})

function report() {
  const host = document.createElement('div')
  host.setAttribute('data-key-usage-report-host', '')
  const sheet = host.appendChild(document.createElement('article'))
  sheet.appendChild(document.createElement('canvas'))
  document.body.append(host)
  return { host, sheet }
}

describe('API key analytics report export', () => {
  it('isolates the report and prepares cloned gradients and CSS colors before capture', async () => {
    const { host, sheet } = report()
    const fill = sheet.appendChild(document.createElement('span'))
    fill.style.backgroundImage = 'linear-gradient(red, blue)'
    const unrelated = document.body.appendChild(document.createElement('aside'))
    const sourceColor = document.documentElement.style.background
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      clearRect: vi.fn(),
      fillRect: vi.fn(),
      getImageData: () => ({ data: new Uint8ClampedArray([16, 32, 48, 255]) })
    } as unknown as CanvasRenderingContext2D)
    capture.mockImplementation(async (_source: HTMLElement, options: Options) => {
      expect(options.ignoreElements(unrelated)).toBe(true)
      expect(options.ignoreElements(host)).toBe(false)
      expect(options.ignoreElements(sheet.querySelector('canvas')!)).toBe(false)
      expect(options.ignoreElements(document.head)).toBe(false)

      const clone = document.implementation.createHTMLDocument()
      const cloneHost = clone.body.appendChild(host.cloneNode(true)) as HTMLElement
      const cloneSheet = cloneHost.querySelector('article')!
      const cloneFill = cloneSheet.querySelector('span')!
      vi.spyOn(cloneSheet, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 720, 1020))
      vi.spyOn(cloneFill, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 0.07, 3))
      Object.defineProperty(clone, 'defaultView', { value: {
        getComputedStyle: (node: HTMLElement) => ({
          getPropertyValue: (property: string) => property === 'background-image'
            ? node.style.backgroundImage || 'linear-gradient(oklch(.6 .12 20), color(display-p3 .1 .2 .3))'
            : ''
        })
      } })
      await options.onclone?.(clone, cloneSheet)

      expect(cloneHost.style.left).toBe('0px')
      expect(clone.documentElement.style.backgroundColor).toBe('rgb(255, 255, 255)')
      expect(clone.body.style.backgroundColor).toBe('rgb(255, 255, 255)')
      expect(cloneSheet.style.backgroundImage.replace(/\s/g, ''))
        .toBe('linear-gradient(rgba(16,32,48,1),rgba(16,32,48,1))')
      expect(cloneFill.style.backgroundImage).toBe('none')
      expect(cloneFill.style.getPropertyPriority('background-image')).toBe('important')
      expect(fill.style.backgroundImage).toBe('linear-gradient(red, blue)')
      expect(document.documentElement.style.background).toBe(sourceColor)
      expect(host.style.left).toBe('')

      const canvas = document.createElement('canvas')
      canvas.toBlob = callback => callback(new Blob(['fixture'], { type: 'image/png' }))
      return canvas
    })

    await expect(exportAnalyticsReport('image', 'report', 1, async () => sheet)).resolves.toBe('saved')
    expect(save).toHaveBeenCalledWith(expect.any(Blob), 'report.png')
  })

  it('cleans up a cloned frame if rendering fails', async () => {
    const { sheet } = report()
    const frame = document.body.appendChild(document.createElement('iframe'))
    capture.mockImplementation(async (_source: HTMLElement, options: Options) => {
      const clone = document.implementation.createHTMLDocument()
      const cloneSheet = clone.body.appendChild(clone.createElement('article'))
      Object.defineProperty(clone, 'defaultView', { value: { frameElement: frame } })
      vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
      await options.onclone?.(clone, cloneSheet)
      throw new Error('capture failed')
    })

    await expect(exportAnalyticsReport('image', 'report', 1, async () => sheet)).rejects.toThrow('capture failed')
    expect(frame.isConnected).toBe(false)
    expect(save).not.toHaveBeenCalled()
  })
})
