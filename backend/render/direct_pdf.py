"""Direct, trusted-cell PDF writer. No URL loading, formula evaluation, or user CSS."""
import hashlib,html,json,math,pathlib,resource,sys,time,re
import fitz,openpyxl
from openpyxl.utils import get_column_letter
FONT_NAMES=['LiberationSans-Regular.ttf','LiberationSans-Bold.ttf','NotoSansKannada-Regular.ttf','NotoSansKannada-Bold.ttf']
# Filled from the checked-in candidate assets; fail closed on replacement.
PINNED={'NotoSansKannada-Regular.ttf': '892b841b0b87ca3c2702bdc78d3031c8220f53e8f5f496ec5e37ccf0ca03ddf7', 'LiberationSans-Bold.ttf': '1b5f2da6f4cadce4c05b9ecebe3a6fcd374eb95ae443605e799f4c3287978939', 'LiberationSans-Regular.ttf': 'bade59d822652f76e6941aa87b40a87c13d1cc70db98ededb5011127efafd1d3', 'NotoSansKannada-Bold.ttf': 'fcb9918669a24e33b1464b33eeac24e9a0f54a50393dfdaeb1e596cfcf2dac47'}
def rgb(c,default=(0,0,0)):
    if c is not None and c.type=='rgb' and isinstance(c.rgb,str):
        return tuple(int(c.rgb[-6:][i:i+2],16)/255 for i in (0,2,4))
    return default
def render(root):
    started=time.monotonic();root=pathlib.Path(root)
    fontbytes={n:(root/'fonts'/n).read_bytes() for n in FONT_NAMES}
    hashes={n:hashlib.sha256(b).hexdigest() for n,b in fontbytes.items()}
    if hashes!=PINNED:raise ValueError('PINNED_FONT_MISMATCH')
    # MuPDF Archive serves named memory bytes only; no filesystem directory or URL fetcher.
    archive=fitz.Archive()
    for n,b in fontbytes.items():archive.add((b,n))
    kfont=fitz.Font(fontbuffer=fontbytes['NotoSansKannada-Regular.ttf'])
    fonts={k:fitz.Font(fontbuffer=fontbytes[n]) for k,n in [('regular',FONT_NAMES[0]),('bold',FONT_NAMES[1])]}
    w=openpyxl.load_workbook(root/'draft.xlsx',data_only=False)
    d=fitz.open();counts=[];cells=0;shaped=0
    for s in w:
        if s.title=='DRAFT_STATUS': chunks=[list(range(1,11))];cols=1;size=(841.89,595.28)
        elif s.title.startswith('FORM_XVII_'):chunks=[list(range(1,33))];cols=25;size=(1190.55,841.89)
        elif s.title=='DATA_QUALITY_SUMMARY':chunks=[[1]+list(range(i,min(i+16,s.max_row+1))) for i in range(2,s.max_row+1,16)];cols=7;size=(1190.55,841.89)
        else:raise ValueError('UNEXPECTED_SHEET')
        for rows in chunks:
            p=d.new_page(width=size[0],height=size[1]);margin=22;shape=p.new_shape();kannada=[]
            widths=[s.column_dimensions[get_column_letter(c)].width*5.25 for c in range(1,cols+1)]
            heights=[s.row_dimensions[r].height or 15 for r in rows]
            scale=min((size[0]-2*margin)/sum(widths),(size[1]-2*margin-24)/sum(heights))
            # Do not magnify source cells; center the controlled grid.
            scale=min(scale,1.5)
            xx=[margin];yy=[margin]
            for v in widths:xx.append(xx[-1]+v*(size[0]-2*margin)/sum(widths))
            for v in heights:yy.append(yy[-1]+v*scale)
            yindex={r:i for i,r in enumerate(rows)}
            merges={};skip=set()
            for mr in s.merged_cells.ranges:
                if mr.min_row not in yindex:continue
                merges[(mr.min_row,mr.min_col)]=(mr.max_row,mr.max_col)
                skip.update((r,c) for r in range(mr.min_row,mr.max_row+1) for c in range(mr.min_col,mr.max_col+1) if (r,c)!=(mr.min_row,mr.min_col))
            for boldflag in [False,True]:
                p.insert_font(fontname='PinnedBold' if boldflag else 'PinnedRegular',fontbuffer=fontbytes[FONT_NAMES[1 if boldflag else 0]])
            for r in rows:
                for col in range(1,cols+1):
                    if (r,col) in skip:continue
                    c=s.cell(r,col);endrow,endcol=merges.get((r,col),(r,col));i=yindex[r]
                    rect=fitz.Rect(xx[col-1],yy[i],xx[endcol],yy[yindex[endrow]+1])
                    if c.fill.patternType=='solid':shape.draw_rect(rect);shape.finish(color=None,fill=rgb(c.fill.fgColor,(1,1,1)))
                    b=c.border
                    for side,a,z in [('top',rect.tl,rect.tr),('bottom',rect.bl,rect.br),('left',rect.tl,rect.bl),('right',rect.tr,rect.br)]:
                        edge=getattr(b,side)
                        if edge and edge.style:shape.draw_line(a,z);shape.finish(color=rgb(edge.color),width=.35*scale)
                    if c.value is None:continue
                    if c.data_type=='f':raise ValueError('FORMULA_NOT_ALLOWED')
                    text=str(c.value);cells+=1
                    if any(ord(x)<32 and x not in '\n\r\t' for x in text):raise ValueError('INVALID_TEXT')
                    glyphfont=kfont if any(0x0c80<=ord(ch)<=0x0cff for ch in text) else fonts['bold' if c.font.b else 'regular']
                    if any(not (glyphfont.has_glyph(ord(ch)) or (ord(ch)<128 and fonts['regular'].has_glyph(ord(ch)))) for ch in text if ch not in '\n\r\t\u200c\u200d'):
                        raise ValueError('UNSUPPORTED_GLYPH '+s.title+'!'+c.coordinate)
                    fs=float(c.font.sz or 11)*scale;bold=bool(c.font.b);key='bold' if bold else 'regular';color=rgb(c.font.color)
                    align={'center':1,'right':2}.get(c.alignment.horizontal,0)
                    pad=1.5*scale;box=rect+(pad,pad,-pad,-pad)
                    # Numeric record values are exact display facts: never wrap digits,
                    # round, use scientific notation, or shrink below the existing font.
                    numeric_cell=(s.title.startswith('FORM_XVII_') and 14<=r<=29 and 5<=col<=20) or (s.title=='DATA_QUALITY_SUMMARY' and r>=2 and 5<=col<=7)
                    if numeric_cell and (any(ch in text for ch in '\n\r\t') or fonts[key].text_length(text,fontsize=fs)>box.width-0.25):
                        raise ValueError('LAYOUT_AMOUNT_WIDTH '+s.title+'!'+c.coordinate)
                    if any(0x0c80<=ord(ch)<=0x0cff for ch in text):
                        shaped+=1
                        css='@font-face {font-family: latin; src: url("LiberationSans-'+('Bold' if bold else 'Regular')+'.ttf");} @font-face {font-family: pinned; src: url("NotoSansKannada-'+('Bold' if bold else 'Regular')+'.ttf");} *{margin:0;padding:0} div {font-family:pinned,latin;font-size:'+str(fs)+'pt;line-height:1.15;text-align:'+['left','center','right'][align]+';color:rgb('+','.join(str(round(v*255)) for v in color)+');}'
                        kannada.append((box,text,css,s.title+'!'+c.coordinate))
                    else:
                        fontname='PinnedBold' if bold else 'PinnedRegular'
                        spare=shape.insert_textbox(box,text,fontname=fontname,fontsize=fs,lineheight=1.1,color=color,align=align)
                        if spare<0:raise ValueError('CELL_TEXT_OVERFLOW '+s.title+'!'+c.coordinate+' '+str(spare))
            shape.commit()
            for box,text,css,coord in kannada:
                before=set(p.get_contents())
                parts=re.split(r'([\u0c80-\u0cff\u200c\u200d]+)',text)
                markup='<div>'+''.join('<span style="font-family:'+('pinned' if any(0x0c80<=ord(ch)<=0x0cff for ch in part) else 'latin')+'">'+html.escape(part).replace('\n','<br>')+'</span>' for part in parts if part)+'</div>'
                spare,factor=p.insert_htmlbox(box,markup,css=css,archive=archive,scale_low=1)
                if spare<0:raise ValueError('CELL_TEXT_OVERFLOW '+coord)
                added=[x for x in p.get_contents() if x not in before and b' Do ' in d.xref_stream(x)]
                if not added:raise ValueError('SHAPED_TEXT_MISSING')
                # PDF ActualText preserves logical Unicode for shaped glyph clusters.
                prefix=('/Span << /ActualText <FEFF'+text.encode('utf-16-be').hex()+'> >> BDC\n').encode()
                d.update_stream(added[0],prefix+d.xref_stream(added[0]))
                d.update_stream(added[-1],d.xref_stream(added[-1])+b'\nEMC')
            footer='DRAFT SPECIMEN - NOT STATUTORILY QUALIFIED' if s.title.startswith('FORM_XVII_') else 'DATA-QUALITY SUMMARY - NOT A STATUTORY REGISTER'
            if s.title=='DRAFT_STATUS':footer='DRAFT ONLY - NOT SIGNED, FILED OR APPROVED'
            p.insert_text((margin,size[1]-15),footer,fontsize=8,fontname="PinnedRegular")
            p.insert_text((size[0]-145,size[1]-15),f'PDF page {len(d)}',fontsize=8,fontname="PinnedRegular")
            if s.title.startswith('FORM_XVII_'):
                p.insert_text((size[0]-145,size[1]-27),s.oddFooter.right.text or '',fontsize=8,fontname="PinnedRegular")
            counts.append({'sheet':s.title,'source_rows':rows,'pdf_page':len(d)})
    d.set_metadata({'title':'Unqualified draft register export','author':'Interim Registers direct renderer','subject':'DRAFT ONLY; not statutory qualification, filing, signature, approval or acceptance.'})
    d.save(root/'draft.pdf',garbage=4,deflate=True,no_new_id=True);d.close()
    (root/'runtime.json').write_text(json.dumps({'python':sys.version.split()[0],'openpyxl':openpyxl.__version__,'pymupdf':fitz.VersionBind,'pdf_engine':'MuPDF direct trusted XLSX cell geometry; Kannada HarfBuzz shaping via Story','font_sha256':hashes,'form_pages':sum(x['sheet'].startswith('FORM_XVII_') for x in counts),'page_map':counts,'cells_written':cells,'shaped_cells':shaped,'duration_seconds':time.monotonic()-started,'max_rss_kib':resource.getrusage(resource.RUSAGE_SELF).ru_maxrss,'xlsx_sha256':hashlib.sha256((root/'draft.xlsx').read_bytes()).hexdigest(),'pdf_sha256':hashlib.sha256((root/'draft.pdf').read_bytes()).hexdigest()},indent=2))
if __name__=='__main__':render(pathlib.Path(sys.argv[1]))
