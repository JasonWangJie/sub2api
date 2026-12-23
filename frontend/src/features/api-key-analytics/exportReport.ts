import { saveAs } from 'file-saver'

export type AnalyticsExportFormat = 'image' | 'pdf'

const reportScale = 1.5
const maxCanvasEdge = 16384
const maxCanvasPixels = 16_000_000

type ReportImage = { blob: Blob; width: number; height: number }

function canvasPNG(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob(blob => {
      if (blob?.size) resolve(blob)
      else reject(new Error('Could not create a report image'))
    }, 'image/png')
  })
}

async function combineImages(images: ReportImage[], width: number, height: number) {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  try {
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Could not initialize the report canvas')
    context.fillStyle = '#ffffff'
    context.fillRect(0, 0, width, height)
    let top = 0
    for (const part of images) {
      const bitmap = await createImageBitmap(part.blob)
      try {
        context.drawImage(bitmap, 0, top)
      } finally {
        bitmap.close()
      }
      top += part.height
    }
    return await canvasPNG(canvas)
  } finally {
    canvas.width = 0
    canvas.height = 0
  }
}

export async function exportAnalyticsReport(
  format: AnalyticsExportFormat,
  fileName: string,
  pageCount: number,
  renderPage: (index: number) => Promise<HTMLElement>
): Promise<'saved' | 'archive'> {
  const { default: html2canvas } = await import('html2canvas')
  const pdf = format === 'pdf'
    ? new (await import('jspdf')).jsPDF({ orientation: 'portrait', unit: 'mm', format: 'a4', compress: true })
    : undefined
  const images: ReportImage[] = []
  for (let index = 0; index < pageCount; index++) {
    const element = await renderPage(index)
    const canvas = await html2canvas(element, {
      scale: reportScale,
      backgroundColor: '#ffffff',
      logging: false,
      windowWidth: 1024,
      scrollX: 0,
      scrollY: 0,
      onclone: (_, clone) => {
        const host = clone.closest<HTMLElement>('[data-key-usage-report-host]')
        if (host) host.style.left = '0'
      }
    })
    try {
      if (pdf) {
        if (index > 0) pdf.addPage()
        const width = Math.min(194, 281 * canvas.width / canvas.height)
        pdf.addImage(canvas, 'PNG', (210 - width) / 2, 8, width, width * canvas.height / canvas.width)
      } else {
        images.push({ blob: await canvasPNG(canvas), width: canvas.width, height: canvas.height })
      }
    } finally {
      canvas.width = 0
      canvas.height = 0
    }
  }
  if (pdf) {
    pdf.save(fileName + '.pdf')
    return 'saved'
  }
  if (images.length === 1) {
    saveAs(images[0].blob, fileName + '.png')
    return 'saved'
  }

  const width = Math.max(...images.map(image => image.width))
  const height = images.reduce((sum, image) => sum + image.height, 0)
  if (height <= maxCanvasEdge && width * height <= maxCanvasPixels) {
    try {
      saveAs(await combineImages(images, width, height), fileName + '.png')
      return 'saved'
    } catch {
      // A browser can impose a lower canvas limit; keep the rendered images for the archive.
    }
  }
  const { zipSync } = await import('fflate')
  const entries: Record<string, Uint8Array> = {}
  for (const [index, image] of images.entries()) {
    const sequence = String(index + 1).padStart(String(images.length).length, '0')
    entries[fileName + '_' + sequence + '.png'] = new Uint8Array(await image.blob.arrayBuffer())
  }
  const archive = zipSync(entries, { level: 0 })
  saveAs(new Blob([archive], { type: 'application/zip' }), fileName + '.zip')
  return 'archive'
}
